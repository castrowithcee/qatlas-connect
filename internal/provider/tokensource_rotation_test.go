package provider_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
	"golang.org/x/net/http/httpproxy"
)

// rotatingProvider is a token endpoint that accepts each refresh token once: it answers a new one with every
// access token and refuses the old one, like a provider that rotates. stored is what the credential holds.
type rotatingProvider struct {
	mu      sync.Mutex
	current string
	issued  int
}

func (p *rotatingProvider) answer(refresh string) (int, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if refresh != p.current {
		return http.StatusBadRequest, `{"error":"invalid_grant"}`
	}
	p.issued++
	p.current = fmt.Sprintf("synthetic-refresh-rotated-%d", p.issued)
	return http.StatusOK, fmt.Sprintf(`{"access_token":"synthetic-access-r%d","token_type":"Bearer",`+
		`"expires_in":600,"scope":"items.read items.write","refresh_token":%q}`, p.issued, p.current)
}

// storeInto makes the harness store a rotated refresh token where its credential reads it, the way the
// vault does, as long as the stored one is still old.
func (h *sampleHarness) storeInto(ctxErr func(error)) {
	h.save = func(ctx context.Context, old, rotated string) (string, error) {
		if err := ctx.Err(); err != nil {
			ctxErr(err)
			return "", err
		}
		h.valuesMu.Lock()
		defer h.valuesMu.Unlock()
		if h.values[config.RoleRefreshToken] != old {
			return h.values[config.RoleRefreshToken], nil
		}
		h.values[config.RoleRefreshToken] = rotated
		return rotated, nil
	}
}

func (h *sampleHarness) refreshToken() string {
	h.valuesMu.Lock()
	defer h.valuesMu.Unlock()
	return h.values[config.RoleRefreshToken]
}

// sibling is a second connection of the same credential that needs other scopes, so it renews on its own.
func (h *sampleHarness) sibling() *sampleHarness {
	return &sampleHarness{server: h.server, clock: h.clock, cache: h.cache, values: h.values, valuesMu: h.valuesMu,
		save: h.save, credential: h.credential, effects: []config.Effect{config.EffectRead}}
}

func TestTokenRotationIsStoredAlthoughTheCallEndedAfterTheAnswer(t *testing.T) {
	h := newSampleHarness()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	provider := &rotatingProvider{current: h.values[config.RoleRefreshToken]}
	h.server.answerFor = func(refresh string) (int, string) {
		status, body := provider.answer(refresh)
		cancel()
		return status, body
	}
	var saveErr error
	h.storeInto(func(err error) { saveErr = err })
	_ = h.callIn(t, ctx, &redact.Redactor{}, "sample.items.get")
	if saveErr != nil {
		t.Fatalf("storing the rotated refresh token ended with the call: %v", saveErr)
	}
	if got := h.refreshToken(); got != "synthetic-refresh-rotated-1" {
		t.Fatalf("stored refresh token = %q, want the rotated one", got)
	}
}

func TestTokenParallelRenewalsWithOtherScopesRedeemOneRefreshToken(t *testing.T) {
	h := newSampleHarness()
	h.effects = []config.Effect{config.EffectRead, config.EffectUpdate}
	provider := &rotatingProvider{current: h.values[config.RoleRefreshToken]}
	h.server.answerFor = provider.answer
	h.server.release = make(chan struct{})
	h.storeInto(func(error) {})
	other := h.sibling()
	errs := make(chan error, 2)
	for _, caller := range []*sampleHarness{h, other} {
		go func() { errs <- caller.call(t, &redact.Redactor{}, "sample.items.get") }()
	}
	time.Sleep(50 * time.Millisecond)
	close(h.server.release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("call failed: %v (class %q)", err, classOf(err))
		}
	}
	if got := provider.issued; got != 2 {
		t.Fatalf("grants = %d, want 2: one per scope set, each with the refresh token the other stored", got)
	}
}

// A source that opened before another renewal finished, but renews only after it, redeems the stored token.
func TestTokenRenewalAfterAnotherOneRedeemsTheStoredRefreshToken(t *testing.T) {
	h := newSampleHarness()
	h.effects = []config.Effect{config.EffectRead, config.EffectUpdate}
	provider := &rotatingProvider{current: h.values[config.RoleRefreshToken]}
	h.server.answerFor = provider.answer
	h.storeInto(func(error) {})
	other := h.sibling()
	other.opened = func() {
		if err := h.call(t, &redact.Redactor{}, "sample.items.get"); err != nil {
			t.Errorf("renewal in between failed: %v", err)
		}
	}
	if err := other.call(t, &redact.Redactor{}, "sample.items.get"); err != nil {
		t.Fatalf("call failed: %v (class %q)", err, classOf(err))
	}
}

func TestTokenWaitingCallGetsATokenWhenTheLeadingCallEnds(t *testing.T) {
	h := newSampleHarness()
	h.effects = []config.Effect{config.EffectRead, config.EffectUpdate}
	h.server.release = make(chan struct{})
	h.server.arrived = make(chan struct{}, 8)
	leaderCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	leader, waiter := make(chan error, 1), make(chan error, 1)
	go func() { leader <- h.callIn(t, leaderCtx, &redact.Redactor{}, "sample.items.get") }()
	<-h.server.arrived
	go func() { waiter <- h.sibling().call(t, &redact.Redactor{}, "sample.items.get") }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-leader; err == nil {
		t.Fatal("the ended call succeeded")
	}
	close(h.server.release)
	select {
	case err := <-waiter:
		if err != nil {
			t.Fatalf("waiting call failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("waiting call got no token after the leading call ended")
	}
}

// A call that waited for the grant of another one tries itself where that failed behind another proxy, and shares
// the failure behind its own.
func TestTokenGrantBehindAnotherProxyFailsForItsCallersAlone(t *testing.T) {
	broken := httpproxy.Config{HTTPSProxy: "http://broken.example.invalid"}
	for name, tc := range map[string]struct {
		proxy  httpproxy.Config
		grants int
	}{"another proxy": {httpproxy.Config{}, 2}, "the same proxy": {broken, 1}} {
		t.Run(name, func(t *testing.T) {
			h := newSampleHarness()
			h.server.release, h.server.arrived = make(chan struct{}), make(chan struct{}, 8)
			h.server.tokenAnswer = func(n int) (int, string) {
				if n == 1 {
					return http.StatusBadGateway, "no gateway"
				}
				return http.StatusOK, `{"access_token":"synthetic-access-2","token_type":"Bearer","expires_in":600}`
			}
			call := func(proxy httpproxy.Config) <-chan error {
				ended := make(chan error, 1)
				go func() {
					ended <- h.callIn(t, provider.WithProxy(context.Background(), proxy), &redact.Redactor{}, "sample.items.get")
				}()
				return ended
			}
			leader := call(broken)
			<-h.server.arrived
			waiter := call(tc.proxy)
			time.Sleep(50 * time.Millisecond)
			close(h.server.release)
			if err := <-leader; err == nil {
				t.Error("the call behind the broken proxy succeeded")
			}
			if err := <-waiter; (err == nil) != (tc.grants == 2) {
				t.Errorf("the waiting call = %v", err)
			}
			if grants, _ := h.server.counts(); grants != tc.grants {
				t.Errorf("%d grants, want %d", grants, tc.grants)
			}
		})
	}
}

func TestTokenWaitEndsWithTheContextOfTheWaitingCall(t *testing.T) {
	h := newSampleHarness()
	h.effects = []config.Effect{config.EffectRead, config.EffectUpdate}
	h.server.release = make(chan struct{})
	h.server.arrived = make(chan struct{}, 8)
	defer close(h.server.release)
	go func() { _ = h.call(t, &redact.Redactor{}, "sample.items.get") }()
	<-h.server.arrived
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := h.sibling().callIn(t, ctx, &redact.Redactor{}, "sample.items.get"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting call = %v, want its own deadline", err)
	}
}

func TestTokenRenewalsOfOtherCredentialsDoNotWaitForEachOther(t *testing.T) {
	h := newSampleHarness()
	h.server.release = make(chan struct{})
	h.server.arrived = make(chan struct{}, 8)
	other := newSampleHarness()
	other.server, other.cache, other.credential = h.server, h.cache, "other"
	for _, caller := range []*sampleHarness{h, other} {
		go func() { _ = caller.call(t, &redact.Redactor{}, "sample.items.get") }()
	}
	for range 2 {
		select {
		case <-h.server.arrived:
		case <-time.After(5 * time.Second):
			t.Fatal("a renewal waited for the renewal of another credential")
		}
	}
	close(h.server.release)
}
