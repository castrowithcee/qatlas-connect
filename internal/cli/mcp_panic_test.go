package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const panicMarker = "PANICMARKER7f3a"

type (
	panickingValue struct{}
	panickingBody  struct{}
	panickingError struct{}
)

func (panickingValue) MarshalJSON() ([]byte, error) { panic(panicMarker) }
func (panickingBody) Read([]byte) (int, error)      { panic(panicMarker) }
func (panickingError) Error() string                { panic(panicMarker) }

// panicPlaces are handlers whose call panics at one place each.
func panicPlaces(t *testing.T) map[string]func(context.Context) (any, error) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
	}))
	t.Cleanup(server.Close)
	return map[string]func(context.Context) (any, error){
		"in the handler":           func(context.Context) (any, error) { panic(panicMarker) },
		"in the core after it":     func(context.Context) (any, error) { return panickingValue{}, nil },
		"in the server after it":   func(context.Context) (any, error) { return nil, panickingError{} },
		"in the body of a request": func(ctx context.Context) (any, error) { return sendPanickingBody(ctx, server.URL) },
		"in a body the tool ignores": func(ctx context.Context) (any, error) {
			_, _ = sendPanickingBody(ctx, server.URL)
			return map[string]any{}, nil
		},
	}
}

func sendPanickingBody(ctx context.Context, url string) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, panickingBody{})
	if err != nil {
		return nil, err
	}
	resp, err := provider.NoRedirectClient(5*time.Second, nil, provider.Trust{}).Do(req)
	if err != nil {
		return nil, provider.Transport("read page", "Fake", err)
	}
	return map[string]any{}, resp.Body.Close()
}

// A panic ends the call it happens in; one that runs at the same time gets its answer, and both are logged.
func TestMCPPanicEndsOnlyItsCall(t *testing.T) {
	for name, place := range panicPlaces(t) {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			bothRun, ended := make(chan struct{}), make(chan struct{})
			registry, path := mcpTestRegistry(t, func(ctx context.Context, _ *config.Resolved, _ *secret.Resolver,
				_ *redact.Redactor, _ json.RawMessage) (any, error) {
				if calls.Add(1) == 1 {
					<-bothRun
					defer close(ended)
					return place(ctx)
				}
				close(bothRun)
				<-ended
				return map[string]any{"note": "fine"}, nil
			})
			invoke := `{"operation":"fake.pages.get","connection":"primary","arguments":{}}`
			byID, stderr := runMCPLines(t, registry, mcpLogOptions(path),
				[]string{mcpLogCall("a", "invoke", invoke), mcpLogCall("b", "invoke", invoke)})
			if stderr != "" {
				t.Errorf("stderr = %q", stderr)
			}
			failed, fine := byID["a"], byID["b"]
			if strings.Contains(fine, `"isError":true`) {
				failed, fine = fine, failed
			}
			if !strings.Contains(failed, `"code":"runtime"`) || !strings.Contains(failed, "fake.pages.get") ||
				strings.Contains(failed, panicMarker) {
				t.Errorf("response of the panicked call = %s, want a runtime error without its text", failed)
			}
			if !strings.Contains(fine, "fine") || !strings.Contains(fine, `"isError":false`) {
				t.Errorf("response of the other call = %s, want its answer", fine)
			}
			wantPanicEntries(t, path, map[string]int{"runtime": 1, "success": 1})
		})
	}
}

func wantPanicEntries(t *testing.T, path string, want map[string]int) {
	t.Helper()
	entries, raw := readMCPLog(t, path)
	got := map[string]int{}
	for _, entry := range entries {
		if entry.Operation != "fake.pages.get" {
			t.Errorf("log entry of %q, want the called tool", entry.Operation)
		}
		got[entry.Result]++
	}
	for result, n := range want {
		if got[result] != n || len(got) != len(want) {
			t.Errorf("logged results = %v, want %v", got, want)
		}
	}
	if strings.Contains(raw, panicMarker) {
		t.Errorf("the log holds the text of the panic: %s", raw)
	}
}

// The command line logs a panic after the handler as a failure too, not as the success it was until then.
func TestInvokeCommandReportsAPanic(t *testing.T) {
	places := panicPlaces(t)
	for _, name := range []string{"in the handler", "in the core after it", "in the body of a request"} {
		t.Run(name, func(t *testing.T) {
			registry, path := mcpTestRegistry(t, func(ctx context.Context, _ *config.Resolved, _ *secret.Resolver,
				_ *redact.Redactor, _ json.RawMessage) (any, error) {
				return places[name](ctx)
			})
			opts := mcpLogOptions(path)
			opts.Input = strings.NewReader("")
			var stdout, stderr bytes.Buffer
			code := run(newRootCommand(opts, registry), opts,
				[]string{"invoke", "fake.pages.get", "--config", path}, &stdout, &stderr)
			if code != exitRuntime || stdout.Len() != 0 || !strings.Contains(stderr.String(), "ended unexpectedly") ||
				strings.Contains(stderr.String(), panicMarker) {
				t.Errorf("exit = %d, stdout = %q, stderr = %q, want a runtime error", code, &stdout, &stderr)
			}
			wantPanicEntries(t, path, map[string]int{"runtime": 1})
		})
	}
}

func TestMCPCallToolReleasesTheCoreLockOnAPanic(t *testing.T) {
	registry, path := mcpLogRegistry(t)
	server := newMCPServer(mcpLogOptions(path), registry, io.Discard, io.Discard)
	server.opts = nil // loading the core dereferences it under the lock
	func() {
		defer func() {
			if recover() == nil {
				t.Error("loading the core did not panic")
			}
		}()
		_, _, _ = server.callTool(context.Background(), "search", json.RawMessage(`{}`), nil, false, &mcpCall{})
	}()
	if !server.coreMu.TryLock() {
		t.Fatal("the lock of the core is still held")
	}
}

// The core hands over its entry before the server prepares the answer, so a later panic must still turn it into
// a failure.
func TestMCPPanicCorrectsAnEntryLoggedAsSuccess(t *testing.T) {
	registry, path := mcpLogRegistry(t)
	server := newMCPServer(mcpLogOptions(path), registry, io.Discard, io.Discard)
	call := &mcpCall{operation: "fake.pages.get", core: &invokelog.Fields{Result: "success"}}
	result, err := server.runToolCall(call, func() (map[string]any, error) { panic(panicMarker) })
	if err == nil || result["isError"] != true || call.core.Result != "runtime" {
		t.Errorf("runToolCall() = %v, %v, entry %q, want a runtime failure in all three", result, err, call.core.Result)
	}
}

// panicOnceWriter panics at its first write.
type panicOnceWriter struct {
	bytes.Buffer
	done bool
}

func (w *panicOnceWriter) Write(p []byte) (int, error) {
	if !w.done {
		w.done = true
		panic(panicMarker)
	}
	return w.Buffer.Write(p)
}

func TestMCPPanicWhileAnsweringKeepsTheServer(t *testing.T) {
	registry, path := mcpLogRegistry(t)
	var stdout panicOnceWriter
	var stderr bytes.Buffer
	server := newMCPServer(mcpLogOptions(path), registry, &stdout, &stderr)
	serve := func(id string) {
		if err := server.serve(context.Background(), strings.NewReader(mcpLogCall(id, "search", `{}`)+"\n")); err != nil {
			t.Fatalf("serve() = %v", err)
		}
	}
	serve("first")
	serve("second")
	if len(server.pending) != 0 || !strings.Contains(stdout.String(), `"id":"second"`) {
		t.Errorf("pending = %d, stdout = %q, want the answer of the second call", len(server.pending), &stdout.Buffer)
	}
	if text := stderr.String(); !strings.Contains(text, "warning") || strings.Contains(text, panicMarker) {
		t.Errorf("stderr = %q, want a warning without the text of the panic", text)
	}
}
