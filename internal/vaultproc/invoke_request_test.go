package vaultproc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// fillMemory runs calls whose requests take all the memory of a process with abandoning, and returns once they
// answered.
func fillMemory(t *testing.T, client *Client) {
	t.Helper()
	for range 2 {
		if _, err := invokeWith(withTimeout(t), client, make([]byte, callMemory/2)); err != nil {
			t.Fatal(err)
		}
	}
}

// abandoning is an Execute that gives up on the handler of every call that sends more than a few bytes; each runs
// until returned is closed.
func abandoning(ran *atomic.Int32, returned chan struct{}) Execute {
	return func(_ context.Context, call *Call) Executed {
		ran.Add(1)
		if len(call.Request) < 100 {
			return Executed{Outcome: []byte("ended"), Entry: callEntry}
		}
		return Executed{Outcome: []byte("gave up"), Entry: callEntry, Ended: returned}
	}
}

// A handler the call gave up on keeps its memory until it returned. Until then a further call waits, and one whose
// time ends before that did not run and says so.
func TestAnAbandonedHandlerKeepsItsMemory(t *testing.T) {
	tv := newTestVault(t)
	var ran atomic.Int32
	returned := make(chan struct{})
	_, client := tv.serve(t, ServerOptions{KeepLog: true, Execute: abandoning(&ran, returned)})
	fillMemory(t, client)

	short, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	answer, err := client.Invoke(short, Invocation{Request: []byte("small")})
	if answer != nil || !errors.Is(err, ErrBusy) || !errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, ErrOutcomeUnknown) || !strings.Contains(err.Error(), "it did not run") {
		t.Errorf("Invoke() = %v, %v, want that it did not run", answer, err)
	}
	waiting := make(chan error, 1)
	go func() { _, err := invokeWith(withTimeout(t), client, []byte("small")); waiting <- err }()
	select {
	case err := <-waiting:
		t.Fatalf("a call ended with %v while the handlers run", err)
	case <-time.After(200 * time.Millisecond):
	}
	if n := ran.Load(); n != 2 {
		t.Errorf("the process ran %d calls, want the two that took the memory", n)
	}
	close(returned)
	if err := <-waiting; err != nil || ran.Load() != 3 {
		t.Errorf("Invoke() after the handlers returned = %v, %d calls ran", err, ran.Load())
	}
}

// A caller that cancels, and a lock, end the wait for memory of a call that did not begin.
func TestAWaitForMemoryEnds(t *testing.T) {
	for name, test := range map[string]struct {
		end  func(server *Server, cancel func())
		want error
	}{
		"canceled": {func(_ *Server, cancel func()) { cancel() }, context.Canceled},
		"locked":   {func(server *Server, _ func()) { _ = server.Close() }, ErrNotRunning},
	} {
		t.Run(name, func(t *testing.T) {
			tv := newTestVault(t)
			var ran atomic.Int32
			returned := make(chan struct{})
			server, client := tv.serve(t, ServerOptions{KeepLog: true, Execute: abandoning(&ran, returned)})
			fillMemory(t, client)
			time.AfterFunc(5*time.Second, func() { close(returned) })
			ctx, cancel := context.WithCancel(withTimeout(t))
			defer cancel()
			time.AfterFunc(200*time.Millisecond, func() { test.end(server, cancel) })
			answer, err := client.Invoke(ctx, Invocation{Request: []byte("small")})
			if answer != nil || !errors.Is(err, test.want) || errors.Is(err, ErrOutcomeUnknown) || ran.Load() != 2 {
				t.Errorf("Invoke() = %v, %v, %d calls ran, want %v and only the first two", answer, err, ran.Load(), test.want)
			}
		})
	}
}

// The process takes no more than a client announced, runs no call it got only a part of, and refuses an
// announcement over the limit.
func TestAnnouncedSizeHolds(t *testing.T) {
	tv := newTestVault(t)
	got := make(chan []byte, 1)
	_, client := tv.serve(t, ServerOptions{Execute: answering(func(_ context.Context, call *Call) []byte {
		got <- bytes.Clone(call.Request)
		return []byte("ended")
	})})
	send := func(announced string, sent int) error {
		t.Helper()
		call, err := client.kit().CallLong(withTimeout(t), opInvoke, []byte(announced))
		if err != nil {
			t.Fatal(err)
		}
		defer call.Close()
		if _, err := call.Write(make([]byte, sent)); err != nil {
			return err
		}
		if err := call.CloseWrite(); err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, call)
		return err
	}
	if err := send("10", 1000); err != nil {
		var code *kitvaultproc.Error
		if !errors.As(err, &code) || code.Code != codeNoLog {
			t.Errorf("a call that sent too much = %v", err)
		}
	}
	if request := <-got; len(request) != 10 {
		t.Errorf("the call got %d bytes, want the 10 announced", len(request))
	}
	if err := send("1000", 10); !notRun(err) {
		t.Errorf("a call that sent too little = %v, want that it did not run", err)
	}
	for _, announced := range []string{"-1", "99999999999", "text"} {
		if err := send(announced, 1); err == nil {
			t.Errorf("a call that announced %q ran", announced)
		}
	}
	if len(got) != 0 {
		t.Error("a call ran without its whole request")
	}
	if _, err := invokeWith(withTimeout(t), client, make([]byte, maxCallRequest+1)); !errors.Is(err, kitvaultproc.ErrTooLarge) {
		t.Errorf("Invoke() of too large a request = %v, want ErrTooLarge", err)
	}
}
