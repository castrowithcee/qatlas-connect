package cli

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// zeros is a file without an end.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// memoryHolder is a provider call that reads more than the memory all calls share, and holds it until free is
// closed or its call ends. Every later call of the provider reads a large answer.
type memoryHolder struct {
	held, free chan struct{}
	later      chan struct{}
}

func (h *memoryHolder) hold(ctx context.Context, _ *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
	_ json.RawMessage) (any, error) {
	select {
	case <-h.held:
		h.later <- struct{}{}
		ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		if _, err := provider.ReadUpload(ctx, io.LimitReader(zeros{}, 1<<20)); err != nil {
			return nil, provider.InvalidResponse("read", "Echo returned an invalid response")
		}
		return map[string]any{}, nil
	default:
	}
	if _, err := provider.ReadUpload(ctx, io.LimitReader(zeros{}, 20<<20)); err != nil {
		return nil, err
	}
	close(h.held)
	select {
	case <-h.free:
	case <-ctx.Done():
	}
	return map[string]any{}, ctx.Err()
}

// holdMemory runs a call that uses up the memory of the vault process.
func holdMemory(t *testing.T) (*echoFixture, *memoryHolder, <-chan ranCommand) {
	t.Helper()
	service := newHeldService(t)
	f := newEchoFixtureOf(t, service.config())
	h := &memoryHolder{held: make(chan struct{}), free: make(chan struct{}), later: make(chan struct{}, 1)}
	if err := registerHeldToolsWith(f.registry, h.hold); err != nil {
		t.Fatal(err)
	}
	ended := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(heldRead, f.path)...)
	select {
	case <-h.held:
	case ran := <-ended:
		t.Fatalf("the call that holds the memory ended with %+v", ran)
	}
	return f, h, ended
}

// wantEntry checks the only entry of operation in the log of want entries.
func wantEntry(t *testing.T, f *echoFixture, want int, operation, result string) {
	t.Helper()
	found := 0
	for _, entry := range entriesAfter(t, f.vault, want, 0) {
		if entry.Operation == operation {
			found++
			if entry.Result != result {
				t.Errorf("entry = %+v, want the result %s", entry, result)
			}
		}
	}
	if found != 1 {
		t.Errorf("%d entries of %s, want one", found, operation)
	}
}

// A change that waits for memory until its time is over never began, says so, and is logged once.
func TestACallWithoutMemoryInTimeDidNotRun(t *testing.T) {
	f, h, ended := holdMemory(t)
	original := invokeTimeout
	invokeTimeout = time.Second
	ran := awaitCommand(t, f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(heldChange, f.path)...))
	invokeTimeout = original
	const want = "qconnect: timeout: the vault process was busy with other calls until the time limit of this one, " +
		"so it did not run; try again in a moment\n"
	if ran.code != exitRuntime || ran.stdout != "" || !strings.HasPrefix(ran.stderr, want) || strings.Contains(ran.stderr, "current state") {
		t.Errorf("%+v, want the prefix %q", ran, want)
	}
	close(h.free)
	if ran := awaitCommand(t, ended); ran.code != exitOK {
		t.Errorf("the call that held the memory ended with %+v", ran)
	}
	wantEntry(t, f, 2, heldChange, "runtime")
	if len(h.later) != 0 {
		t.Error("the change reached the provider")
	}
}

func TestInterruptAndLockEndAWaitForMemory(t *testing.T) {
	t.Run("interrupt", func(t *testing.T) {
		f, h, ended := holdMemory(t)
		feed := &interruptFeed{}
		waiting := f.start(t, &Options{Redactor: &redact.Redactor{}, interrupt: feed.context}, commandOf(heldChange, f.path)...)
		time.Sleep(300 * time.Millisecond)
		feed.fire()
		if ran := awaitCommand(t, waiting); ran.code != exitInterrupted || !strings.Contains(ran.stderr, "the call was interrupted") {
			t.Errorf("%+v, want an interrupt", ran)
		}
		close(h.free)
		awaitCommand(t, ended)
		wantEntry(t, f, 2, heldChange, "canceled")
		if len(h.later) != 0 {
			t.Error("the change reached the provider")
		}
	})
	t.Run("lock", func(t *testing.T) {
		f, h, ended := holdMemory(t)
		waiting := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(heldChange, f.path)...)
		time.Sleep(300 * time.Millisecond)
		if code, stdout, stderr := runRegistry(t, f.registry, "vault", "lock", "--config", f.path); code != exitOK {
			t.Fatalf("lock: exit %d, %q, %q", code, stdout, stderr)
		}
		// The change never began, so nothing may have been applied.
		if ran := awaitCommand(t, waiting); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, "qconnect: vault-locked: ") {
			t.Errorf("%+v, want vault-locked", ran)
		}
		awaitCommand(t, ended)
		if len(h.later) != 0 {
			t.Error("the change reached the provider")
		}
	})
}

// An answer a call could not read for want of memory ends with a timeout that says so, whatever the provider made
// of it. The call began before the memory was used up.
func TestAnAnswerWithoutMemoryInTimeIsATimeout(t *testing.T) {
	for operation, want := range map[string]string{heldRead: "the vault process\n", heldChange: "the vault process; the " +
		"change may have been applied, read the current state before repeating it\n"} {
		t.Run(operation, func(t *testing.T) {
			service := newHeldService(t)
			f := newEchoFixtureOf(t, service.config())
			h := &memoryHolder{held: make(chan struct{}), free: make(chan struct{}), later: make(chan struct{}, 1)}
			began := make(chan struct{}, 2)
			err := registerHeldToolsWith(f.registry, func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
				red *redact.Redactor, arguments json.RawMessage) (any, error) {
				began <- struct{}{}
				if len(began) == 1 {
					<-h.held // the first call waits until the second one took the memory
				}
				return h.hold(ctx, resolved, secrets, red, arguments)
			})
			if err != nil {
				t.Fatal(err)
			}
			first := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(operation, f.path)...)
			for deadline := time.Now().Add(30 * time.Second); len(began) == 0 && time.Now().Before(deadline); {
				time.Sleep(10 * time.Millisecond)
			}
			second := f.start(t, &Options{Redactor: &redact.Redactor{}}, commandOf(heldWait, f.path)...)
			ran := awaitCommand(t, first)
			text := "qconnect: timeout: " + operation + ": the answer could not be read in time, because other calls held the memory of " + want
			if ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, text) {
				t.Errorf("%+v, want the prefix %q", ran, text)
			}
			close(h.free)
			awaitCommand(t, second)
			wantEntry(t, f, 2, operation, "timeout")
		})
	}
}
