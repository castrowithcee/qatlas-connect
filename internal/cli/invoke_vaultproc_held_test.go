package cli

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The held tools, one that reads, one that changes data and one that waits, answer only once the service of their
// connection does, which a test decides.
const (
	heldRead   = "echo.held.get"
	heldChange = "echo.held.update"
	heldWait   = "echo.held.wait"
)

func registerHeldTools(registry *capability.Registry) error {
	return registerHeldToolsWith(registry, askHeld)
}

func registerHeldToolsWith(registry *capability.Registry, handler capability.Handler) error {
	for id, effect := range map[string]capability.Effect{heldRead: capability.EffectRead,
		heldChange: capability.EffectUpdate, heldWait: capability.EffectRead} {
		descriptor := capability.Descriptor{ID: id, Version: 1, Description: "Echo", Provider: "echo", Waits: id == heldWait,
			Risk: capability.Risk{Effect: effect, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
			InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}
		if effect != capability.EffectRead {
			descriptor.Risk.Idempotency, descriptor.Risk.Confirmation = capability.IdempotencyIdempotent, capability.ConfirmationRequired
		}
		if err := registry.Register("echo", capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
			return err
		}
	}
	return nil
}

func askHeld(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	_ json.RawMessage) (any, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolved.BaseURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := provider.NoRedirectClient(time.Hour, nil, provider.TrustOf(value)).Do(req)
	if err != nil {
		return nil, provider.Transport("ask", "Echo", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, provider.Fail("ask", "Echo refused")
	}
	return map[string]any{"result": "pass"}, nil
}

// heldRegistry holds the held tools, the load tool, the rotating tools and the file tools alone, for a process of
// its own.
func heldRegistry() *capability.Registry {
	registry := capability.NewRegistry()
	err := registry.RegisterProvider(echoProvider, nil)
	if err == nil {
		err = errors.Join(registerHeldTools(registry), registerLoadTool(registry), registerRotatingTools(registry),
			registerFileTools(registry))
	}
	if err != nil {
		panic(err)
	}
	return registry
}

// heldService is the service of the held tools. It tells reached of each request and answers it with status once
// open is closed, or drops it once its client is gone.
type heldService struct {
	*httptest.Server
	reached  chan struct{}
	open     chan struct{}
	status   atomic.Int32
	requests atomic.Int32
}

func newHeldService(t *testing.T) *heldService {
	t.Helper()
	s := &heldService{reached: make(chan struct{}, 64), open: make(chan struct{})}
	s.status.Store(http.StatusOK)
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.requests.Add(1)
		select {
		case s.reached <- struct{}{}:
		default:
		}
		select {
		case <-s.open:
			w.WriteHeader(int(s.status.Load()))
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// config has the connection held, which may read and change data at the service.
func (s *heldService) config() string {
	certificate, _ := json.Marshal(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})))
	return fmt.Sprintf(`version: 4
services:
  held: {provider: echo, base_url: %q, ca_certificates: %s}
credentials:
  kept: {type: vault}
connections:
  held: {service: held, credential: kept, effects: [read, update]}
defaults: {}
`, s.URL, certificate)
}

func (s *heldService) awaitRequest(t *testing.T) {
	t.Helper()
	select {
	case <-s.reached:
	case <-time.After(30 * time.Second):
		t.Fatal("no request reached the service within 30 s")
	}
}

// newHeldFixture is an echoFixture with the held tools and their service.
func newHeldFixture(t *testing.T) (*echoFixture, *heldService) {
	t.Helper()
	service := newHeldService(t)
	f := newEchoFixtureOf(t, service.config())
	if err := registerHeldTools(f.registry); err != nil {
		t.Fatal(err)
	}
	return f, service
}

// commandOf is the command line that calls a held tool.
func commandOf(operation, path string) []string {
	args := []string{"invoke", operation, "--connection", "held", "--config", path}
	switch operation {
	case heldWait:
		args[0] = "wait"
	case heldChange:
		args = append(args, "--confirm")
	}
	return args
}

// ranCommand is how a command ended.
type ranCommand struct {
	code           int
	stdout, stderr string
}

// start runs a command beside the test.
func (f *echoFixture) start(t *testing.T, opts *Options, args ...string) <-chan ranCommand {
	ended := make(chan ranCommand, 1)
	go func() {
		code, stdout, stderr := runOptions(t, f.registry, opts, args...)
		ended <- ranCommand{code, stdout, stderr}
	}()
	return ended
}

func awaitCommand(t *testing.T, ended <-chan ranCommand) ranCommand {
	t.Helper()
	select {
	case ran := <-ended:
		return ran
	case <-time.After(30 * time.Second):
		t.Fatal("the command did not end within 30 s")
	}
	return ranCommand{}
}

// entriesAfter waits until the log of the vault v holds want entries and returns them, once their chain and their
// check values hold and unsigned of them have none.
func entriesAfter(t *testing.T, v *vault.Vault, want, unsigned int) []loggedEntry {
	t.Helper()
	dir := filepath.Dir(v.Dir())
	var entries []loggedEntry
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		entries, _ = logEntries(t, dir)
		if len(entries) >= want || time.Now().After(deadline) {
			break
		}
	}
	key, err := v.LogKey()
	if err != nil {
		t.Fatal(err)
	}
	defer key.Clear()
	report, err := invokelog.VerifyWith(v.Dir(), key)
	if err != nil {
		t.Fatal(err)
	}
	unverified := 0
	for _, day := range report.Days {
		unverified += day.Unverified
	}
	if len(entries) != want || report.Broken || unverified != unsigned {
		t.Fatalf("the log holds %+v, broken %t, want %d entries, %d of them without a check value", entries,
			report.Broken, want, unsigned)
	}
	return entries
}
