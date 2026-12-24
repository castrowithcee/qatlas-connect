package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const lockedChange = "qconnect: runtime: the vault was locked during the call; read the current state before " +
	"repeating it\n" + unsureStep + "\n"

// wantCutByLock checks what the caller of a held tool and the log say of a call that a lock ended.
func wantCutByLock(t *testing.T, f *echoFixture, operation string, ran ranCommand) {
	t.Helper()
	text, result := "qconnect: vault-locked: ", "vault-locked"
	if operation == heldChange {
		text, result = lockedChange, "canceled"
	}
	if ran.code != exitRuntime || ran.stdout != "" || !strings.HasPrefix(ran.stderr, text) {
		t.Errorf("exit %d, stdout %q, stderr %q, want the prefix %q", ran.code, ran.stdout, ran.stderr, text)
	}
	if entry := entriesAfter(t, f.vault, 1, 0)[0]; entry.Operation != operation || entry.Result != result ||
		entry.RespBytes != nil {
		t.Errorf("entry = %+v, want the result %s", entry, result)
	}
}

// A lock ends a running call. One that reads says that the vault is locked, a change that it may have been applied.
func TestLockEndsRunningCalls(t *testing.T) {
	for _, operation := range []string{heldRead, heldChange, heldWait} {
		t.Run(operation, func(t *testing.T) {
			f, service := newHeldFixture(t)
			ended := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(operation, f.path)...)
			service.awaitRequest(t)
			if code, stdout, stderr := runRegistry(t, f.registry, "vault", "lock", "--config", f.path); code != exitOK {
				t.Fatalf("lock: exit %d, %q, %q", code, stdout, stderr)
			}
			wantCutByLock(t, f, operation, awaitCommand(t, ended))
			if n := service.requests.Load(); n != 1 {
				t.Errorf("%d requests, want the call not repeated", n)
			}
		})
	}
}

// startWithin runs operation against a server that locks itself after a time opts sets from limit. A server that
// locked before the call reached the service is replaced by one with a longer time.
func (f *echoFixture) startWithin(t *testing.T, service *heldService, operation string,
	opts func(limit time.Duration) vaultproc.ServerOptions) (<-chan ranCommand, *vaultproc.Server, time.Duration) {
	t.Helper()
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	for limit := 500 * time.Millisecond; limit < 30*time.Second; limit *= 3 {
		awaitLocked(context.Background(), f.client)
		server, _ := serveCallsWith(t, f.vault, opts(limit))
		ended := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(operation, f.path)...)
		select {
		case <-service.reached:
			return ended, server, limit
		case <-ended:
		}
		_ = server.Close()
		if err := os.RemoveAll(filepath.Join(f.vault.Dir(), "logs")); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("no call reached the service before the vault process locked itself")
	return nil, nil, 0
}

// The end of the maximum unlock time ends running calls as a lock does.
func TestMaximumUnlockTimeEndsRunningCalls(t *testing.T) {
	for _, operation := range []string{heldRead, heldChange, heldWait} {
		t.Run(operation, func(t *testing.T) {
			f, service := newHeldFixture(t)
			ended, server, _ := f.startWithin(t, service, operation, func(limit time.Duration) vaultproc.ServerOptions {
				return vaultproc.ServerOptions{MaxUnlock: limit}
			})
			ran := awaitCommand(t, ended)
			<-server.Done()
			wantCutByLock(t, f, operation, ran)
		})
	}
}

// The idle time never locks the vault during a call, and starts anew after it.
func TestIdleTimeDoesNotEndACall(t *testing.T) {
	f, service := newHeldFixture(t)
	ended, server, idle := f.startWithin(t, service, heldRead, func(limit time.Duration) vaultproc.ServerOptions {
		return vaultproc.ServerOptions{IdleTimeout: limit}
	})
	select {
	case <-server.Done():
		t.Fatal("the vault process locked itself during a call")
	case <-time.After(3 * idle):
	}
	close(service.open)
	if ran := awaitCommand(t, ended); ran.code != exitOK {
		t.Errorf("the call ended with %+v, want its result", ran)
	}
	select {
	case <-server.Done():
	case <-time.After(30 * time.Second):
		t.Error("the vault process did not lock itself after the call")
	}
}

// sendWait hands the vault process a call with options, over the operation for waits or the one for other calls.
func (f *echoFixture) sendWait(t *testing.T, operation string, options *capability.WaitOptions,
	waits bool) application.Outcome {
	t.Helper()
	request, err := json.Marshal(map[string]any{"config_path": f.path, "wait": options, "request": application.InvokeRequest{
		Operation: operation, Connection: "held", Arguments: json.RawMessage(`{}`)}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	answer, err := f.client.Invoke(ctx, vaultproc.Invocation{Request: request, Waits: waits})
	if err != nil {
		t.Fatal(err)
	}
	_ = answer.Logged(nil)
	return application.DecodeOutcome(answer.Outcome)
}

// The process decides itself which calls get the time of a wait.
func TestOnlyToolsThatWaitGetTheTimeOfAWait(t *testing.T) {
	if vaultproc.WaitLimit != maxWaitTimeout+waitGrace {
		t.Errorf("WaitLimit = %s, want the longest wait of the command", vaultproc.WaitLimit)
	}
	f, service := newHeldFixture(t)
	close(service.open)
	for _, test := range []struct {
		operation string
		options   *capability.WaitOptions
		waits     bool
		want      string
	}{
		{heldRead, &capability.WaitOptions{Limit: time.Hour, Interval: time.Minute}, true, "does not wait"},
		{heldWait, &capability.WaitOptions{Limit: 3 * time.Hour, Interval: time.Minute}, true, "at most 2h0m0s"},
		{heldWait, &capability.WaitOptions{Limit: time.Hour}, true, "at least 5s"},
		{heldWait, nil, true, "could not read"},
		{heldWait, &capability.WaitOptions{Limit: time.Hour, Interval: time.Minute}, false, "could not read"},
		{heldWait, &capability.WaitOptions{Limit: time.Hour, Interval: time.Minute}, true, ""},
	} {
		outcome := f.sendWait(t, test.operation, test.options, test.waits)
		if text := fmt.Sprint(outcome.Err); !strings.Contains(text, test.want) || (test.want == "") != (outcome.Err == nil) {
			t.Errorf("%+v: %v, want %q", test, outcome.Err, test.want)
		}
	}
	if n := service.requests.Load(); n != 1 {
		t.Errorf("%d requests, want only the wait that is allowed", n)
	}
}
