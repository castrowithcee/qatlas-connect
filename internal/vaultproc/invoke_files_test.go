package vaultproc

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// asking is an Execute whose calls ask for local files through ask, and answer its error.
func asking(ask func(ctx context.Context, files *CallFiles) error) ServerOptions {
	return ServerOptions{KeepLog: true, Execute: answering(func(ctx context.Context, call *Call) []byte {
		return fmt.Append(nil, ask(ctx, call.Files))
	})}
}

// mirror answers every request with its own text and data.
func mirror(_ context.Context, request, data []byte) (answer, answerData []byte) {
	return request, data
}

func outcomeOf(t *testing.T, answer *Answer, err error) string {
	t.Helper()
	if err != nil {
		t.Fatalf("Invoke() = %v", err)
	}
	if err := answer.Logged(nil); err != nil {
		t.Errorf("Logged() = %v", err)
	}
	return strings.TrimSpace(string(answer.Outcome))
}

// Several goroutines of a call may ask at once, as an HTTP client that sends one file while the handler opens
// another. Each gets its own answer, however large the data is.
func TestFileRequestsGetTheirOwnAnswers(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, asking(func(_ context.Context, files *CallFiles) error {
		var all sync.WaitGroup
		errs := make([]error, 4)
		for i := range errs {
			all.Go(func() {
				into := make([]byte, MaxFileData)
				for _, size := range []int{0, 1, 4 << 10, 100 << 10, MaxFileData} {
					request := fmt.Sprintf(`{"from":%d,"size":%d}`, i, size)
					data := bytes.Repeat([]byte{byte('a' + i), '\n'}, size/2+1)[:size]
					answer, n, err := files.Ask([]byte(request), data, into)
					if err != nil || string(answer) != request || !bytes.Equal(into[:n], data) {
						errs[i] = fmt.Errorf("%s: answer %q with %d bytes, %w", request, answer, n, err)
						return
					}
				}
			})
		}
		all.Wait()
		return errors.Join(errs...)
	}))
	answer, err := client.Invoke(withTimeout(t), Invocation{Files: mirror})
	if got := outcomeOf(t, answer, err); got != "<nil>" {
		t.Error(got)
	}
}

// A handler the call gave up on gets an error for every file it still asks for, and the client nothing after the
// outcome.
func TestAnAbandonedHandlerGetsNoMoreFiles(t *testing.T) {
	tv := newTestVault(t)
	ended := make(chan struct{})
	late := make(chan error, 1)
	_, client := tv.serve(t, ServerOptions{KeepLog: true, Execute: func(_ context.Context, call *Call) Executed {
		go func() {
			defer close(ended)
			for {
				if _, _, err := call.Files.Ask([]byte("{}"), nil, nil); err != nil {
					late <- err
					return
				}
			}
		}()
		time.Sleep(50 * time.Millisecond)
		return Executed{Outcome: []byte("gave up"), Entry: callEntry, Ended: ended}
	}})
	answer, err := client.Invoke(withTimeout(t), Invocation{Files: mirror})
	if got := outcomeOf(t, answer, err); got != "gave up" {
		t.Errorf("outcome = %q", got)
	}
	if err := <-late; !errors.Is(err, errCallOver) {
		t.Errorf("Ask() after the outcome = %v, want errCallOver", err)
	}
}

// What a client sends in place of a valid answer ends the request with an error and is not read any further. The
// call goes on without its files.
func TestInvalidFileAnswersAreRefused(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, asking(func(_ context.Context, files *CallFiles) error {
		_, _, first := files.Ask([]byte("{}"), nil, make([]byte, 10))
		_, _, second := files.Ask([]byte("{}"), nil, make([]byte, 10))
		if !errors.Is(second, errFileAnswer) {
			return fmt.Errorf("second request: %w", second)
		}
		return first
	}))
	for name, answer := range map[string]string{
		"no size":            "{}\n",
		"a negative size":    "-1 {}\n",
		"more than asked":    "11 {}\n01234567890",
		"more than a piece":  "99999999999 {}\n",
		"a line without end": strings.Repeat("0", 2*maxFileAnswer),
	} {
		call, err := client.kit().CallLong(withTimeout(t), opInvoke, announce(0))
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewReader(call)
		for range 3 { // the id, the admission and the request
			if _, err := lines.ReadString('\n'); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := io.WriteString(call, answer); err != nil {
			t.Fatal(err)
		}
		if outcome, err := lines.ReadString('\n'); err != nil || strings.TrimSpace(outcome) != errFileAnswer.Error() {
			t.Errorf("%s: outcome %q, %v", name, outcome, err)
		}
		_ = call.Close()
	}
}

// A client that answers a request although its call was canceled meanwhile is still heard: it may have finished a
// file.
func TestAFileAnswerCountsAfterTheCallWasCanceled(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, asking(func(ctx context.Context, files *CallFiles) error {
		answer, _, err := files.Ask([]byte("commit"), nil, nil)
		if ctx.Err() == nil {
			return errors.New("the call was not canceled")
		}
		return errors.Join(err, errors.New(string(answer)))
	}))
	ctx, cancel := context.WithCancel(withTimeout(t))
	defer cancel()
	answer, err := client.Invoke(ctx, Invocation{Files: func(awaited context.Context, _, _ []byte) (_, _ []byte) {
		cancel()
		<-awaited.Done()
		time.Sleep(300 * time.Millisecond) // until the process knows
		return []byte("committed"), nil
	}})
	if got := outcomeOf(t, answer, err); got != "committed" {
		t.Errorf("outcome = %q, want the answer", got)
	}
}

// A lock and the end of a call end the wait for an answer on both sides.
func TestALockEndsAFileRequest(t *testing.T) {
	tv := newTestVault(t)
	asked := make(chan error, 1)
	server, client := tv.serve(t, asking(func(_ context.Context, files *CallFiles) error {
		_, _, err := files.Ask([]byte("commit"), nil, nil)
		asked <- err
		return err
	}))
	answer, err := client.Invoke(withTimeout(t), Invocation{Files: func(awaited context.Context, _, _ []byte) (_, _ []byte) {
		go func() { _ = server.Close() }()
		<-awaited.Done()
		return []byte("too late"), nil
	}})
	if answer == nil || !errors.Is(err, ErrLockedDuringCall) {
		t.Errorf("Invoke() = %v, %v, want ErrLockedDuringCall", answer, err)
	}
	if err := <-asked; !errors.Is(err, context.Canceled) {
		t.Errorf("Ask() = %v, want the end of the call", err)
	}
}

// A file system that hangs does not hold up a caller that canceled, and a caller without files ends a call that asks.
func TestACallEndsWithoutAFileAnswer(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, asking(func(_ context.Context, files *CallFiles) error {
		_, _, err := files.Ask([]byte("read"), nil, nil)
		return err
	}))
	ctx, cancel := context.WithCancel(withTimeout(t))
	defer cancel()
	hangs := make(chan struct{})
	defer close(hangs)
	start := time.Now()
	answer, err := client.Invoke(ctx, Invocation{Files: func(context.Context, []byte, []byte) (_, _ []byte) {
		cancel()
		<-hangs
		return nil, nil
	}})
	if answer == nil || !errors.Is(err, context.Canceled) || time.Since(start) > 3*deliveryTime {
		t.Errorf("Invoke() = %v, %v after %s, want it canceled", answer, err, time.Since(start))
	}
	if answer, err := client.Invoke(withTimeout(t), Invocation{}); answer == nil || !errors.Is(err, errFileAsked) || answer.Logged(nil) != nil {
		t.Errorf("Invoke() without files = %v, %v, want errFileAsked and the entry left to the process", answer, err)
	}
}
