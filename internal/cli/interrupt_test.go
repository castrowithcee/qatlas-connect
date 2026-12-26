package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// interruptFeed stands in for the signal of a run: the test ends the context the run asked for.
type interruptFeed struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (f *interruptFeed) context(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	f.mu.Lock()
	f.cancel = cancel
	f.mu.Unlock()
	return ctx, cancel
}

// fire interrupts the run, as the first signal would.
func (f *interruptFeed) fire() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancel != nil {
		f.cancel()
	}
}

func shortenInterruptGrace(t *testing.T, d time.Duration) {
	t.Helper()
	previous := interruptGrace
	interruptGrace = callLimit(d)
	t.Cleanup(func() { interruptGrace = previous })
}

// stuckProvider is a tool handler that interrupts the run it serves. A provider that ignores its context
// then waits for release; any other waits for the context and reports it, as a provider does.
func stuckProvider(feed *interruptFeed, ignoresContext bool, release <-chan struct{}) func(context.Context,
	*config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
	return func(ctx context.Context, _ *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
		_ json.RawMessage) (any, error) {
		feed.fire()
		if ignoresContext {
			<-release
			return map[string]any{"ok": true}, nil
		}
		<-ctx.Done()
		return nil, provider.Transport("send message", "Fake", ctx.Err())
	}
}

const interruptedUnsure = "the call was interrupted; read the current state before repeating it"

// A change that a signal cancels may have been applied: the run writes its one log entry and its audit
// event, advises to read the state, and exits with the code of an interrupt, also where the provider
// ignores the cancellation and the run has to give up on it.
func TestInterruptedChangeIsLoggedOnce(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	for name, ignoresContext := range map[string]bool{
		"a provider that stops": false, "a provider that ignores its context": true,
	} {
		t.Run(name, func(t *testing.T) {
			shortenInterruptGrace(t, 50*time.Millisecond)
			feed, release := &interruptFeed{}, make(chan struct{})
			registry, path := mcpSendRegistryWith(t, stuckProvider(feed, ignoresContext, release))
			opts := &Options{Config: path, Input: strings.NewReader(""), Redactor: &redact.Redactor{},
				Secrets: callSecrets(path, nil), interrupt: feed.context}
			var stdout, stderr bytes.Buffer
			start := time.Now()
			code := run(newRootCommand(opts, registry), opts, []string{"invoke", "fake.messages.send", "--connection",
				"target", "--arg", "text=hi", "--confirm", "--config", path}, &stdout, &stderr)
			close(release)

			want := "qconnect: runtime: " + interruptedUnsure + "\n" + unsureStep + "\n"
			if code != exitInterrupted || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) ||
				!strings.Contains(stderr.String(), `"result":"canceled"`) || time.Since(start) > 10*time.Second {
				t.Errorf("exit=%d stdout=%q stderr=%q, want exit %d, prefix %q and the audit event", code,
					stdout.String(), stderr.String(), exitInterrupted, want)
			}
			// The provider answers after the run gave up on it: nothing more is written.
			time.Sleep(100 * time.Millisecond)
			entries, _ := logEntries(t, filepath.Dir(path))
			if len(entries) != 1 || entries[0].Operation != "fake.messages.send" || entries[0].Result != "canceled" {
				t.Errorf("log entries = %+v, want one with the result canceled", entries)
			}
		})
	}
}

// Reading the arguments from stdin ends at once with the interrupt, not with a message about a time limit.
func TestInterruptEndsReadingStdin(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	feed := &interruptFeed{}
	registry, path := mcpSendRegistry(t)
	opts := &Options{Config: path, Input: blockingReader(t), Redactor: &redact.Redactor{},
		Secrets: callSecrets(path, nil), interrupt: feed.context}
	time.AfterFunc(50*time.Millisecond, feed.fire)
	var stdout, stderr bytes.Buffer
	start := time.Now()
	code := run(newRootCommand(opts, registry), opts, []string{"invoke", "fake.messages.send", "--connection",
		"target", "--confirm", "--config", path}, &stdout, &stderr)

	if code != exitInterrupted || stdout.Len() != 0 || !strings.Contains(stderr.String(), "interrupted while reading") ||
		strings.Contains(stderr.String(), "did not end within") || time.Since(start) > 10*time.Second {
		t.Errorf("exit=%d stdout=%q stderr=%q, want an interrupt", code, stdout.String(), stderr.String())
	}
	if entries, _ := logEntries(t, filepath.Dir(path)); len(entries) != 0 {
		t.Errorf("log entries = %+v, want none: nothing ran", entries)
	}
}

// 'wait' ends the same way, with a code of its own that no result of a wait uses.
func TestInterruptedWaitExitsWithItsOwnCode(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	for _, code := range waitResultCodes {
		if code == exitInterrupted {
			t.Fatalf("exit code %d is the code of a wait result", code)
		}
	}
	shortenInterruptGrace(t, 50*time.Millisecond)
	feed, release := &interruptFeed{}, make(chan struct{})
	defer close(release)
	registry := waitRegistryWith(t, stuckProvider(feed, true, release))
	cfg := vaulted(t, registry, writeConfig(t, validConfig))
	opts := &Options{Input: strings.NewReader(""), Redactor: &redact.Redactor{},
		Secrets: callSecrets(cfg, nil), interrupt: feed.context}
	var stdout, stderr bytes.Buffer
	code := run(newRootCommand(opts, registry), opts, []string{"wait", "bookstack.pages.wait", "--config", cfg},
		&stdout, &stderr)

	if code != exitInterrupted || stdout.Len() != 0 || !strings.Contains(stderr.String(), "the call was interrupted; try again") {
		t.Errorf("exit=%d stdout=%q stderr=%q, want exit %d and no result", code, stdout.String(), stderr.String(),
			exitInterrupted)
	}
	if entries, _ := logEntries(t, filepath.Dir(cfg)); len(entries) != 1 || entries[0].Operation != "bookstack.pages.wait" {
		t.Errorf("log entries = %+v, want one for the wait", entries)
	}
}

// An MCP server that a signal stops ends its running calls, logs each of them once even though no answer is
// written, and does not wait for a provider that ignores the cancellation.
func TestInterruptedMCPServerLogsItsRunningCalls(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	// The server waits twice the grace, so the log entry of the given-up call has the second half to be written.
	shortenInterruptGrace(t, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	registry, path := mcpSendRegistryWith(t, func(context.Context, *config.Resolved, *secret.Resolver,
		*redact.Redactor, json.RawMessage) (any, error) {
		cancel()
		<-release
		return map[string]any{"ok": true}, nil
	})
	var stdout, stderr bytes.Buffer
	opts := &Options{Config: path, Redactor: &redact.Redactor{}, Secrets: callSecrets(path, nil)}
	server := newMCPServer(opts, registry, &stdout, &stderr)
	input, writer := newBlockedInput(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{`+mcpTestMeta+
		`,"name":"invoke","arguments":{"operation":"fake.messages.send","connection":"target","arguments":{"text":"hi"},"confirm":true}}}`+"\n")
	defer writer.Close()

	err := server.serve(ctx, input)
	var exit *cobracli.Exit
	if !errors.As(err, &exit) || exit.Code != exitInterrupted || stdout.Len() != 0 {
		t.Errorf("serve() = %v, stdout %q, want exit %d and no answer", err, stdout.String(), exitInterrupted)
	}
	entries, _ := logEntries(t, filepath.Dir(path))
	if len(entries) != 1 || entries[0].Path != "mcp" || entries[0].Operation != "fake.messages.send" ||
		entries[0].Result != "canceled" {
		t.Errorf("log entries = %+v, want one of the call with the result canceled", entries)
	}
}

// A server that waits for nothing ends at once, though its read of stdin never returns.
func TestInterruptEndsAnIdleMCPServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	registry, path := mcpSendRegistry(t)
	opts := &Options{Config: path, Redactor: &redact.Redactor{}, Secrets: callSecrets(path, nil)}
	server := newMCPServer(opts, registry, &bytes.Buffer{}, &bytes.Buffer{})
	input, writer := newBlockedInput(t, "")
	defer writer.Close()
	time.AfterFunc(50*time.Millisecond, cancel)

	start := time.Now()
	err := server.serve(ctx, input)
	var exit *cobracli.Exit
	if !errors.As(err, &exit) || exit.Code != exitInterrupted || time.Since(start) > 5*time.Second {
		t.Errorf("serve() = %v after %s, want exit %d at once", err, time.Since(start), exitInterrupted)
	}
}

// newBlockedInput is a stdin that delivers first and then stays open, so a read of it never returns until
// the writer is closed.
func newBlockedInput(t *testing.T, first string) (*io.PipeReader, *io.PipeWriter) {
	t.Helper()
	reader, writer := io.Pipe()
	if first != "" {
		go func() { _, _ = io.WriteString(writer, first) }()
	}
	t.Cleanup(func() { _ = writer.Close() })
	return reader, writer
}
