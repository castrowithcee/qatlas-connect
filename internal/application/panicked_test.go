package application

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const panicMarker = "PANICMARKER7f3a"

// panickingValue panics when the core encodes the answer of the handler, panickingBody when net/http reads it.
type panickingValue struct{}

func (panickingValue) MarshalJSON() ([]byte, error) { panic(panicMarker) }

type panickingBody struct{}

func (panickingBody) Read([]byte) (int, error) { panic(panicMarker) }

// A panic anywhere in a call ends that call with a runtime error, one log entry and one audit event, and
// nothing repeats what the panic said.
func TestAPanicEndsItsCallWithOneFailedEntry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	defer server.Close()
	handlers := map[string]func(context.Context) (any, error){
		"in the handler":    func(context.Context) (any, error) { panic(panicMarker) },
		"after the handler": func(context.Context) (any, error) { return panickingValue{}, nil },
		"in a request body": func(ctx context.Context) (any, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, panickingBody{})
			if err != nil {
				return nil, err
			}
			resp, err := provider.NoRedirectClient(5*time.Second, nil, provider.Trust{}).Do(req)
			if err != nil {
				return nil, provider.Transport("delete page", "Fake", err)
			}
			return map[string]any{"ok": true}, resp.Body.Close()
		},
	}
	for name, handler := range handlers {
		for graceName, grace := range map[string]time.Duration{"waiting": 0, "with a grace": 5 * time.Second} {
			t.Run(name+" "+graceName, func(t *testing.T) {
				core, log, audit := abandonCore(t, func(ctx context.Context, _ *config.Resolved, _ *secret.Resolver,
					_ *redact.Redactor, _ json.RawMessage) (any, error) {
					return handler(ctx)
				})
				core.SetAbandonGrace(grace)
				response, err := core.Invoke(context.Background(), deleteRequest())
				if err == nil || ErrorCode(err) != output.CodeRuntime || len(response.Result) != 0 {
					t.Fatalf("Invoke() = %+v, %v, want a runtime error", response, err)
				}
				if text := err.Error(); strings.Contains(text, panicMarker) ||
					!strings.Contains(text, "read the current state before repeating it") {
					t.Errorf("message = %q, want the hint and nothing of the panic", text)
				}
				wantOneFailure(t, log, audit)
			})
		}
	}
}

func wantOneFailure(t *testing.T, log *entryLog, audit *bytes.Buffer) {
	t.Helper()
	entries := log.all()
	if len(entries) != 1 || entries[0].Result != "runtime" || entries[0].RespBytes != nil ||
		entries[0].Operation != "fake.pages.delete" || entries[0].Connection != "primary" {
		t.Errorf("log entries = %+v, want one failure of the call", entries)
	}
	if text := audit.String(); strings.Count(text, "\n") != 1 || !strings.Contains(text, `"result":"runtime"`) ||
		strings.Contains(text, panicMarker) {
		t.Errorf("audit = %q, want one failed event", text)
	}
}

// A handler the call gave up on still runs, and its panic must not reach anyone.
func TestAPanicOfAnAbandonedHandlerIsDropped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	release, finished := make(chan struct{}), make(chan struct{})
	core, log, _ := abandonCore(t, func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
		json.RawMessage) (any, error) {
		defer close(finished)
		cancel()
		<-release
		panic(panicMarker)
	})
	core.SetAbandonGrace(time.Millisecond)
	if _, err := core.Invoke(ctx, deleteRequest()); err == nil {
		t.Fatal("Invoke() succeeded, want the cancellation")
	}
	close(release)
	<-finished
	time.Sleep(50 * time.Millisecond) // an uncaught panic ends the test process in this time
	if entries := log.all(); len(entries) != 1 || entries[0].Result != "canceled" {
		t.Errorf("log entries = %+v, want one with the result canceled", entries)
	}
}

func TestAPanicErrorNamesOnlyWhatIsKnown(t *testing.T) {
	read := NewPanicError(testDescriptor("fake.pages.get", capability.EffectRead, capability.ConfirmationNone)).Error()
	if !strings.Contains(read, "fake.pages.get") || strings.Contains(read, "current state") {
		t.Errorf("message of a read = %q, want the tool and no hint about a change", read)
	}
	if none := NewPanicError(capability.Descriptor{}).Error(); strings.Contains(none, `""`) ||
		strings.Contains(none, "current state") {
		t.Errorf("message without a tool = %q", none)
	}
}

// Nothing can recover a stack overflow, so the way of an answer through the core must bound its recursion.
func TestDeeplyNestedAnswersDoNotOverflowTheStack(t *testing.T) {
	native := func(depth int) any {
		value := any("x")
		for range depth {
			value = map[string]any{"a": []any{value}}
		}
		return value
	}
	const raw = 4 << 20
	tests := map[string]struct {
		answer any
		ok     bool
	}{
		"as deep as a decoder allows": {native(4990), true},
		"deeper":                      {native(200_000), false},
		"raw":                         {json.RawMessage(strings.Repeat("[", raw) + strings.Repeat("]", raw)), false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			descriptor := testDescriptor("fake.pages.delete", capability.EffectDelete, capability.ConfirmationRequired)
			descriptor.OutputSchema = json.RawMessage(`{"type":"object"}`)
			core, _, _ := deleteCore(t, descriptor, func(context.Context, *config.Resolved, *secret.Resolver,
				*redact.Redactor, json.RawMessage) (any, error) {
				return map[string]any{"deep": tt.answer}, nil
			})
			_, err := core.Invoke(context.Background(), deleteRequest())
			if tt.ok != (err == nil) || err != nil && ErrorCode(err) != CodeInvalidProviderResult {
				t.Fatalf("Invoke() = %v, want success = %t or an invalid response", err, tt.ok)
			}
		})
	}
}
