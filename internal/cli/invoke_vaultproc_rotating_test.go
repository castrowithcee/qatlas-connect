package cli

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The rotating tools, one that reads and one that waits, renew their access token at a service that accepts each
// refresh token once.
const (
	rotatingRead = "rotating.items.get"
	rotatingWait = "rotating.items.wait"
)

var rotatingProvider = config.ProviderMetadata{ID: "rotating", Name: "Rotating", SecretRoles: config.TokenSecretRoles(),
	Tools: []config.ToolMetadata{{ID: rotatingRead, Effect: config.EffectRead}, {ID: rotatingWait, Effect: config.EffectRead}},
	Token: &config.TokenMetadata{Scopes: map[string][]string{rotatingRead: {"items"}, rotatingWait: {"items"}}}}

func registerRotatingTools(registry *capability.Registry) error {
	if err := registry.RegisterProvider(rotatingProvider, nil); err != nil {
		return err
	}
	for _, tool := range rotatingProvider.Tools {
		if err := registry.Register("rotating", capability.Operation{Handler: askRotating(tool.ID),
			Descriptor: capability.Descriptor{ID: tool.ID, Version: 1, Description: "Rotating", Provider: "rotating",
				Waits: tool.ID == rotatingWait,
				Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
					Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
				InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}}); err != nil {
			return err
		}
	}
	return nil
}

func askRotating(tool string) capability.Handler {
	return func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
		_ json.RawMessage) (any, error) {
		source, err := provider.OpenTokenSource(ctx, resolved, secrets, red, provider.TokenOptions{
			Token: *rotatingProvider.Token, Grants: map[config.TokenProcedure]provider.TokenGrant{
				config.TokenConsent: redeemAt(resolved.BaseURL + "/token")}})
		if err != nil {
			return nil, err
		}
		resp, err := source.Read(ctx, provider.NoRedirectClient(time.Hour, nil, source.Trust()), tool,
			func(access string) (*http.Request, error) {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolved.BaseURL+"/items", nil)
				if err == nil {
					req.Header.Set("Authorization", "Bearer "+access)
				}
				return req, err
			})
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, provider.Fail(tool, "the service refused")
		}
		return map[string]any{"result": "pass"}, nil
	}
}

func redeemAt(endpoint string) provider.TokenGrant {
	return func(ctx context.Context, request provider.TokenRequest) (provider.Token, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
			strings.NewReader(url.Values{"refresh_token": {request.Secrets.RefreshToken}}.Encode()))
		if err != nil {
			return provider.Token{}, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := provider.NoRedirectClient(time.Hour, nil, request.Secrets.Trust).Do(req)
		if err != nil {
			return provider.Token{}, provider.Transport("redeem", "the token endpoint", err)
		}
		defer resp.Body.Close()
		return provider.ReadTokenAnswer("redeem", resp, time.Now())
	}
}

// updateService is the service of the tools a test updates qconnect under. A request waits while the path it asks
// for is held when it arrives.
type updateService struct {
	*httptest.Server
	arrived chan string // the path of each request

	mu       sync.Mutex
	held     map[string]chan struct{}
	current  string   // the refresh token the service accepts
	redeemed []string // every refresh token it was sent
}

func newUpdateService(t *testing.T) *updateService {
	t.Helper()
	s := &updateService{arrived: make(chan string, 64), held: map[string]chan struct{}{}, current: "synthetic-refresh-0"}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		gate := s.held[r.URL.Path]
		answer := "{}"
		if r.URL.Path == "/token" {
			_ = r.ParseForm()
			answer = s.redeem(r.PostForm.Get("refresh_token"))
		}
		s.mu.Unlock()
		s.arrived <- r.URL.Path
		if gate != nil {
			select {
			case <-gate:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if answer == "" {
			w.WriteHeader(http.StatusBadRequest)
			answer = `{"error":"invalid_grant"}`
		}
		_, _ = fmt.Fprint(w, answer)
	}))
	t.Cleanup(s.Close)
	return s
}

// redeem answers a token request, or "" where it refuses it. The caller holds mu.
func (s *updateService) redeem(refresh string) string {
	s.redeemed = append(s.redeemed, refresh)
	if refresh != s.current {
		return ""
	}
	s.current = fmt.Sprintf("synthetic-refresh-%d", len(s.redeemed))
	return fmt.Sprintf(`{"access_token":"synthetic-access-%d","token_type":"Bearer","expires_in":3600,"scope":"items",`+
		`"refresh_token":%q}`, len(s.redeemed), s.current)
}

// hold makes the requests for path wait that arrive before pass is called, until release is.
func (s *updateService) hold(path string) (release func()) {
	gate := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held[path] = gate
	return sync.OnceFunc(func() { close(gate) })
}

func (s *updateService) pass(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.held, path)
}

// tokens returns the refresh tokens the service was sent and the one it accepts now.
func (s *updateService) tokens() (redeemed []string, current string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.redeemed...), s.current
}

// await waits for the next request, which must be for path, while the command that sends it runs.
func (s *updateService) await(t *testing.T, path string, command <-chan ranCommand) {
	t.Helper()
	select {
	case got := <-s.arrived:
		if got != path {
			t.Fatalf("the service got a request for %s, want %s", got, path)
		}
	case ran := <-command:
		t.Fatalf("%+v before its request for %s", ran, path)
	case <-time.After(30 * time.Second):
		t.Fatalf("no request for %s within 30 s", path)
	}
}

func (s *updateService) config() string {
	certificate, _ := json.Marshal(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})))
	return fmt.Sprintf(`version: 4
services:
  held: {provider: echo, base_url: %q, ca_certificates: %s}
  rotating: {provider: rotating, base_url: %q, ca_certificates: %s}
credentials:
  kept: {type: vault}
  consent: {type: vault, provider: rotating}
connections:
  held: {service: held, credential: kept, effects: [read, update]}
  rotating: {service: rotating, credential: consent, effects: [read]}
defaults: {}
`, s.URL+"/held", certificate, s.URL, certificate)
}
