package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// entryLog keeps the entries of the invocation log in memory.
type entryLog struct {
	mu      sync.Mutex
	entries []invokelog.Fields
}

func (l *entryLog) Append(f invokelog.Fields) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, f)
	return nil
}

func (l *entryLog) all() []invokelog.Fields {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]invokelog.Fields(nil), l.entries...)
}

// abandonCore returns a core whose one tool, a confirmed delete, runs handler, and the log and audit it writes.
func abandonCore(t *testing.T, handler capability.Handler) (*Core, *entryLog, *bytes.Buffer) {
	t.Helper()
	return deleteCore(t, testDescriptor("fake.pages.delete", capability.EffectDelete, capability.ConfirmationRequired),
		handler)
}

// deleteCore is abandonCore for a tool of the caller's contract.
func deleteCore(t *testing.T, descriptor capability.Descriptor,
	handler capability.Handler) (*Core, *entryLog, *bytes.Buffer) {
	t.Helper()
	registry := capability.NewRegistry()
	if err := registry.Register("fake", capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
		t.Fatal(err)
	}
	cfg := config.New()
	cfg.Services["s"] = config.Service{Provider: "fake", BaseURL: "https://example.invalid"}
	cfg.Credentials["c"] = config.Credential{Type: config.CredentialTypeEnv, Values: map[string]string{"token": "T"}}
	cfg.Connections["primary"] = config.Connection{Service: "s", Credential: "c",
		Effects: []config.Effect{config.EffectRead, config.EffectDelete}}
	redactor := &redact.Redactor{}
	core := New(registry, cfg, secret.NewWith(func(string) string { return "x" }, nil, nil, redactor), redactor)
	log, audit := &entryLog{}, &bytes.Buffer{}
	core.SetInvokeLog(log, "cli", nil)
	core.SetAudit(audit)
	return core, log, audit
}

func deleteRequest() InvokeRequest {
	return InvokeRequest{Operation: "fake.pages.delete", Connection: "primary", Confirmed: true,
		Arguments: json.RawMessage(`{"id":"1"}`)}
}

// A handler that ignores the end of its context must not hold the call up: it returns after the grace with
// exactly one log entry and one audit event, and what the handler writes later is dropped.
func TestInvokeGivesUpOnAHandlerThatIgnoresItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release, finished := make(chan struct{}), make(chan struct{})
	core, log, audit := abandonCore(t, func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
		json.RawMessage) (any, error) {
		cancel()
		<-release
		close(finished)
		return map[string]any{"ok": true}, nil
	})
	core.SetAbandonGrace(20 * time.Millisecond)

	start := time.Now()
	_, err := core.Invoke(ctx, deleteRequest())
	if !errors.Is(err, context.Canceled) || time.Since(start) > 5*time.Second {
		t.Fatalf("Invoke() = %v after %s, want the cancellation soon", err, time.Since(start))
	}
	core.lateAuditText("late line")
	close(release)
	<-finished
	core.lateReplacedAudit("id", "fake.pages.delete", "primary")

	entries := log.all()
	if len(entries) != 1 || entries[0].Operation != "fake.pages.delete" || entries[0].Result != "canceled" {
		t.Errorf("log entries = %+v, want one with the result canceled", entries)
	}
	if got := strings.Count(audit.String(), "\n"); got != 1 || strings.Contains(audit.String(), "late") ||
		!strings.Contains(audit.String(), `"result":"canceled"`) {
		t.Errorf("audit = %q, want exactly the event of the call", audit.String())
	}
}

// A provider that reports the cancelled request as a connection it could not reach did not fail that way.
func TestCancellationIsNotReportedAsUnreachable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	core, log, _ := abandonCore(t, func(_ context.Context, _ *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
		_ json.RawMessage) (any, error) {
		cancel()
		return nil, provider.Transport("delete page", "Fake", errors.New("use of closed connection"))
	})
	core.SetAbandonGrace(time.Second)

	if _, err := core.Invoke(ctx, deleteRequest()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Invoke() = %v, want the cancellation", err)
	}
	if entries := log.all(); len(entries) != 1 || entries[0].Result != "canceled" {
		t.Errorf("log entries = %+v, want one with the result canceled", entries)
	}
}

// Without a grace the call waits for its handler, as every other caller of the core expects.
func TestInvokeWaitsForItsHandlerWithoutAGrace(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	core, _, _ := abandonCore(t, func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
		json.RawMessage) (any, error) {
		cancel()
		time.Sleep(30 * time.Millisecond)
		return map[string]any{"ok": true}, nil
	})
	if _, err := core.Invoke(ctx, deleteRequest()); err != nil {
		t.Fatalf("Invoke() = %v, want the answer of the handler", err)
	}
}
