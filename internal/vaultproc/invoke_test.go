package vaultproc

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// Requests and outcomes of several MiB pass whole, and the process that ran one call runs the next.
func TestInvokeCarriesLargeCalls(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{Execute: func(_ context.Context, call *Call) []byte {
		return bytes.Repeat(call.Request, 3)
	}})
	request := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	for range 2 {
		got, err := client.Invoke(withTimeout(t), request)
		if err != nil || !bytes.Equal(bytes.TrimSuffix(got, []byte("\n")), bytes.Repeat(request, 3)) {
			t.Fatalf("Invoke() = %d bytes, %v, want the request three times", len(got), err)
		}
	}
}

// A call gets the secrets of the first connection it is bound to and of no other one, not even an approved one.
func TestCallSecretsServeOneConnection(t *testing.T) {
	tv := newTestVault(t)
	other := tv.scope
	other.Connection = "other"
	if err := tv.vault.Approve([]vault.Scope{other}); err != nil {
		t.Fatal(err)
	}
	var unbound, foreign, rebound, stored error
	var value string
	_, client := tv.serve(t, ServerOptions{Execute: func(ctx context.Context, call *Call) []byte {
		_, _, unbound = call.Secrets.Get(ctx, "wiki", "token", tv.scope)
		call.Secrets.Bind(tv.scope)
		value, _, _ = call.Secrets.Get(ctx, "wiki", "token", tv.scope)
		_, _, foreign = call.Secrets.Get(ctx, "wiki", "token", other)
		call.Secrets.Bind(other)
		_, _, rebound = call.Secrets.Get(ctx, "wiki", "token", other)
		_, stored = call.Secrets.StoreRefreshToken(ctx, "wiki", other, "old", "new")
		return nil
	}})
	if _, err := client.Invoke(withTimeout(t), nil); err != nil {
		t.Fatal(err)
	}
	if want := tv.snap.Secrets["wiki"]["token"]; value != want || value == "" {
		t.Errorf("Get() = %q, want the secret of the connection the call is bound to", value)
	}
	for name, err := range map[string]error{"unbound": unbound, "another connection": foreign,
		"bound again": rebound, "a store for another connection": stored} {
		if !errors.Is(err, vault.ErrApprovalRequired) {
			t.Errorf("%s: %v, want ErrApprovalRequired", name, err)
		}
	}
	if _, _, err := client.Get(withTimeout(t), "wiki", "token", other); err != nil {
		t.Errorf("Get() of the other connection by itself = %v, want it approved", err)
	}
}

// A caller that cancels, and one that is gone, ends the request to the provider. The first one still learns
// nothing but its cancellation, and no call is run twice.
func TestInvokeEndsWithItsCaller(t *testing.T) {
	reached, ended := make(chan struct{}, 1), make(chan struct{}, 1)
	service := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		reached <- struct{}{}
		<-r.Context().Done()
		ended <- struct{}{}
	}))
	defer service.Close()
	var ran atomic.Int32
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{Execute: func(ctx context.Context, _ *Call) []byte {
		ran.Add(1)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, service.URL, nil)
		if err != nil {
			return []byte(err.Error())
		}
		resp, err := service.Client().Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return []byte("ended")
	}})
	await := func(name string, c <-chan struct{}) {
		t.Helper()
		select {
		case <-c:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: nothing after 10 s", name)
		}
	}

	ctx, cancel := context.WithCancel(withTimeout(t))
	go func() { <-reached; cancel() }()
	outcome, err := client.Invoke(ctx, nil)
	if err != nil || string(outcome) != "ended\n" {
		t.Errorf("Invoke() = %q, %v, want how the canceled call ended", outcome, err)
	}
	await("canceled", ended)

	call, err := client.kit().CallLong(withTimeout(t), opInvoke, nil)
	if err != nil {
		t.Fatal(err)
	}
	await("gone, reached", reached)
	_ = call.Close()
	await("gone", ended)
	if n := ran.Load(); n != 2 {
		t.Errorf("the process ran %d calls, want 2", n)
	}
}

// A call that began and whose outcome does not arrive is reported as such and not run again; one that never
// began tells why.
func TestInvokeIsNeverRepeated(t *testing.T) {
	var ran atomic.Int32
	tv := newTestVault(t)
	server, client := tv.serve(t, ServerOptions{Execute: func(context.Context, *Call) []byte {
		ran.Add(1)
		panic("synthetic")
	}})
	if _, err := client.Invoke(withTimeout(t), nil); !errors.Is(err, ErrOutcomeUnknown) || ran.Load() != 1 {
		t.Errorf("Invoke() = %v after %d runs, want ErrOutcomeUnknown after one", err, ran.Load())
	}
	_ = server.Close()
	if _, err := client.Invoke(withTimeout(t), nil); !errors.Is(err, ErrNotRunning) || errors.Is(err, ErrOutcomeUnknown) {
		t.Errorf("Invoke() without a process = %v, want ErrNotRunning", err)
	}
}

// More calls than there are slots wait for one, within their own time, and a process without Execute runs none.
func TestInvokeWaitsForASlot(t *testing.T) {
	tv := newTestVault(t)
	release := make(chan struct{})
	began := make(chan struct{}, invokeSlots)
	_, client := tv.serve(t, ServerOptions{Execute: func(context.Context, *Call) []byte {
		began <- struct{}{}
		<-release
		return nil
	}})
	results := make(chan error, invokeSlots)
	for range invokeSlots {
		go func() { _, err := client.Invoke(withTimeout(t), nil); results <- err }()
	}
	for range invokeSlots {
		<-began
	}
	short, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := client.Invoke(short, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Invoke() without a free slot = %v, want the end of its time", err)
	}
	close(release)
	for range invokeSlots {
		if err := <-results; err != nil {
			t.Errorf("Invoke() = %v", err)
		}
	}
}

func TestInvokeNeedsAProcessThatExecutes(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	_, err := client.Invoke(withTimeout(t), nil)
	if !errors.Is(err, kitvaultproc.ErrUnknownOperation) || errors.Is(err, ErrOutcomeUnknown) {
		t.Errorf("Invoke() = %v, want an unknown operation", err)
	}
}
