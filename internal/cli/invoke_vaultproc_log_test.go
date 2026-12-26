package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// entryCheck checks the entry each call of a test adds to the log.
type entryCheck struct {
	f       *echoFixture
	written int
}

// want fails the test unless the last call added one signed entry of operation with result, and with the size of
// the response where it succeeded.
func (c *entryCheck) want(t *testing.T, operation, result string) {
	t.Helper()
	c.written++
	entry := entriesAfter(t, c.f.vault, c.written, 0)[c.written-1]
	if entry.Operation != operation || entry.Result != result || entry.Path != "cli" || entry.Connection != "held" ||
		entry.ReqBytes == nil || *entry.ReqBytes != 2 {
		t.Errorf("entry = %+v, want %s with the result %s", entry, operation, result)
	}
	if size := entry.RespBytes; (size != nil) != (result == "success") ||
		size != nil && *size != int64(len(`{"result":"pass"}`)) {
		t.Errorf("entry = %+v, want the size of a response where there was one", entry)
	}
}

// However a call ends, the vault process writes its one entry, with a check value.
func TestEachCallInTheVaultProcessHasOneEntry(t *testing.T) {
	f, service := newHeldFixture(t)
	check := &entryCheck{f: f}
	panics := registerPanickingTool(t, f)

	feed := &interruptFeed{}
	ended := f.start(t, &Options{Redactor: &redact.Redactor{}, interrupt: feed.context}, commandOf(heldChange, f.path)...)
	service.awaitRequest(t)
	feed.fire()
	if ran := awaitCommand(t, ended); ran.code != exitInterrupted {
		t.Errorf("interrupted: %+v, want exit %d", ran, exitInterrupted)
	}
	check.want(t, heldChange, "canceled")

	run := func(operation, want string) {
		t.Helper()
		_, stdout, stderr := runRegistry(t, f.registry, commandOf(operation, f.path)...)
		if !strings.Contains(stdout+stderr, want) {
			t.Errorf("%s: %q, %q, want %q", operation, stdout, stderr, want)
		}
	}
	limit := invokeTimeout
	shortenInvokeTimeout(t, time.Second)
	run(heldRead, "qconnect: timeout: ")
	check.want(t, heldRead, "timeout")
	invokeTimeout = limit

	close(service.open)
	run(heldRead, `{"result":"pass"}`)
	check.want(t, heldRead, "success")
	service.status.Store(http.StatusTeapot)
	run(heldRead, "Echo refused")
	check.want(t, heldRead, "provider-error")
	run(panics, "ended unexpectedly")
	check.want(t, panics, "runtime")
	if _, err := f.vault.Revoke([]string{"held"}); err != nil {
		t.Fatal(err)
	}
	run(heldRead, "approval-required")
	check.want(t, heldRead, "approval-required")
}

// registerPanickingTool adds a tool that panics and returns its ID.
func registerPanickingTool(t *testing.T, f *echoFixture) string {
	t.Helper()
	descriptor := capability.Descriptor{ID: "echo.panics.get", Version: 1, Description: "Echo", Provider: "echo",
		Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
			Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
		InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}
	if err := f.registry.Register("echo", capability.Operation{Descriptor: descriptor, Handler: func(context.Context,
		*config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
		panic("synthetic")
	}}); err != nil {
		t.Fatal(err)
	}
	return descriptor.ID
}

// sendHeld hands the vault process a call to a held tool as another program of the user could, which claims origin.
func (f *echoFixture) sendHeld(t *testing.T, operation string, origin map[string]any) (*vaultproc.Answer, error) {
	t.Helper()
	request, err := json.Marshal(map[string]any{"config_path": f.path, "origin": origin,
		"request": application.InvokeRequest{Operation: operation, Connection: "held", Arguments: json.RawMessage(`{}`),
			Confirmed: true}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return f.client.Invoke(ctx, vaultproc.Invocation{Request: request})
}

// A caller that never reports its response keeps neither the entry nor the slot of its call for long.
func TestASilentCallerLeavesTheEntryWithoutTheSize(t *testing.T) {
	f, service := newHeldFixture(t)
	close(service.open)
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), f.client)
	serveCallsWith(t, f.vault, vaultproc.ServerOptions{ReportTime: 100 * time.Millisecond})
	session, err := invokelog.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	answer, err := f.sendHeld(t, heldRead, map[string]any{"path": "mcp", "session": session, "req_bytes": 77,
		"client": invokelog.ClientInfo{Name: "probe", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	entry := entriesAfter(t, f.vault, 1, 0)[0]
	if entry.RespBytes != nil || entry.Path != "mcp" || entry.Session != session || entry.Client == nil ||
		entry.Client.Name != "probe" || entry.ReqBytes == nil || *entry.ReqBytes != 77 {
		t.Errorf("entry = %+v, want what the caller said of itself and no size of a response", entry)
	}
	late := int64(12)
	if err := answer.Logged(&late); err != nil {
		t.Errorf("Logged() after the entry was written = %v", err)
	}
	entriesAfter(t, f.vault, 1, 0)
}

// What a caller claims never keeps an entry out of the log and never changes what the process knows itself.
func TestAFalseOriginStaysOutOfTheEntry(t *testing.T) {
	f, service := newHeldFixture(t)
	close(service.open)
	service.status.Store(http.StatusTeapot)
	size := int64(12)
	for i, origin := range []map[string]any{
		{"path": "web", "session": "0123456789abcdef", "req_bytes": 1},
		{"path": "mcp", "session": "a\nline", "req_bytes": 1},
		{"path": "cli", "client": invokelog.ClientInfo{Name: strings.Repeat("x", 4096), Version: "1"}},
		{"path": "cli", "req_bytes": -1},
		{},
	} {
		answer, err := f.sendHeld(t, heldChange, origin)
		if err != nil {
			t.Fatal(err)
		}
		if err := answer.Logged(&size); err != nil {
			t.Errorf("%v: Logged() = %v", origin, err)
		}
		entry := entriesAfter(t, f.vault, i+1, 0)[i]
		if entry.Path != "cli" || entry.Session != "" || entry.Client != nil || entry.RespBytes != nil ||
			entry.Operation != heldChange || entry.Connection != "held" || entry.Effect != "update" ||
			entry.Result != "provider-error" {
			t.Errorf("%v: entry = %+v, want only what the process knows", origin, entry)
		}
	}
}

// A call that found no slot did not run: its caller writes the entry.
func TestARefusedCallIsLoggedByItsCaller(t *testing.T) {
	f, service := newHeldFixture(t)
	// A slow system starts another call before the first refusal arrives, so more than one may be refused.
	refused, others := make(chan struct{}, 1024), make(chan struct{}, 1024)
	started := 0
	for full := false; !full; {
		started++
		go func() {
			answer, err := f.sendHeld(t, heldRead, map[string]any{"path": "cli"})
			if errors.Is(err, vaultproc.ErrBusy) {
				refused <- struct{}{}
			} else if answer != nil {
				_ = answer.Logged(nil)
			}
			others <- struct{}{}
		}()
		select {
		case <-refused:
			full = true
		case <-time.After(10 * time.Millisecond):
		}
	}
	code, _, stderr := runRegistry(t, f.registry, commandOf(heldRead, f.path)...)
	if code != exitRuntime || !strings.Contains(stderr, "already runs as many calls") {
		t.Errorf("exit %d, %q, want a busy vault process", code, stderr)
	}
	entriesAfter(t, f.vault, 1, 0)
	close(service.open)
	for range started {
		<-others
	}
	ran := started - 1 - len(refused) // the loop took one refusal
	entriesAfter(t, f.vault, ran+1, 0)
}

// The process finds an expired log file it cannot remove only after the caller has the result; the warning still
// reaches the caller.
func TestALogWarningAfterTheResultReachesTheCaller(t *testing.T) {
	if runtime.GOOS != "windows" && os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	f, service := newHeldFixture(t)
	close(service.open)
	day := time.Now().UTC().AddDate(0, 0, -100)
	logs := filepath.Join(f.vault.Dir(), "logs")
	if err := invokelog.SeedDayFiles(f.vault.Dir(), 1, false, day); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(logs, day.Format("2006-01-02")+".jsonl")
	if err := invokelog.SeedDayFiles(f.vault.Dir(), 1, false, time.Now().AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	// Windows removes no file that is open, and elsewhere a day file that cannot be read is not removed.
	if open, err := os.Open(old); err != nil {
		t.Fatal(err)
	} else {
		t.Cleanup(func() { _ = open.Close() })
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(old, 0); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, stderr := runRegistry(t, f.registry, commandOf(heldRead, f.path)...)
	if code != exitOK || !strings.Contains(stdout, `{"result":"pass"}`) ||
		strings.Count(stderr, "expired log files could not be removed") != 1 {
		t.Errorf("exit %d, %q, %q, want the result and one warning", code, stdout, stderr)
	}
}
