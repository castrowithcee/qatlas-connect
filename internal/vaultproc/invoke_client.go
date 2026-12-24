package vaultproc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

var (
	// ErrBusy reports a tool call the vault process did not run because no slot or no memory became
	// free for it.
	ErrBusy = errors.New("the vault process already runs as many calls as it may, so this one did not run; " +
		"try again in a moment")
	// ErrOutcomeUnknown reports a tool call that began, or may have begun, and whose outcome did not arrive. Such
	// a call is never run again by itself.
	ErrOutcomeUnknown = kitvaultproc.ErrOutcomeUnknown
	// ErrLockedBeforeCall reports a tool call that did not run because the vault process locked after it took the
	// call and before it began. It wraps ErrNotRunning.
	ErrLockedBeforeCall = fmt.Errorf("%w: the vault was locked before the call ran", ErrNotRunning)
	// ErrLockedDuringCall reports such a call that ended because the vault process locked. It wraps
	// ErrOutcomeUnknown.
	ErrLockedDuringCall = fmt.Errorf("%w: the vault was locked during the call", ErrOutcomeUnknown)
)

// beginTime is how long a call the client gave up on may still begin. Within it the process almost always says
// whether the call began, and that decides who writes its log entry.
const beginTime = time.Second

// Invocation is one tool call for the vault process.
type Invocation struct {
	Request []byte
	// Waits asks for the time of 'qconnect wait' instead of that of an invoke.
	Waits bool
	// Files answers what the process asks about the local files of the call; nil ends a call that asks.
	Files FileAnswerer
}

// FileAnswerer answers one request about a local file, which the process sent with data, and returns with the answer
// the data that goes with it, at most MaxFileData and valid until the next request. The answer is one line. ctx ends
// when the process no longer waits for the answer or the call ended.
type FileAnswerer func(ctx context.Context, request, data []byte) (answer, answerData []byte)

// Answer is a tool call that ran or may have run. Its log entry is the process's to write; see Logged.
type Answer struct {
	// Outcome is what Execute returned, nil where it did not arrive.
	Outcome []byte

	client *Client
	id     string
	conn   context.Context // ends only when this side ends the connection
	hangUp context.CancelFunc
	call   *kitvaultproc.LongCall
	lines  *bufio.Reader
	logged error // what Logged returns where the outcome did not arrive
	// fileData holds the data of the last request about a local file.
	fileData []byte
}

// Invoke runs a tool call in the vault process. Where ctx is canceled, the process ends the call and still answers
// how it ended; the wait for that is short. Without an Answer the call did not run. An Answer with an error means
// that it may have run and that its outcome is not known: ErrLockedDuringCall, another ErrOutcomeUnknown, or the
// error of ctx.
func (c *Client) Invoke(ctx context.Context, call Invocation) (*Answer, error) {
	if err := errors.Join(c.check(), ctx.Err()); err != nil {
		return nil, err
	}
	answer, err := c.invokeOnce(ctx, call)
	if errors.Is(err, kitvaultproc.ErrNotBegun) && errors.Is(err, ErrNotRunning) && c.openedWithMachineKey(ctx) {
		answer, err = c.invokeOnce(ctx, call)
	}
	if errors.Is(err, ErrUpdatedBeforeCall) {
		answer, err = c.invokeAtSuccessor(ctx, call)
	}
	switch {
	case err == nil:
		return answer, nil
	case errors.Is(ctx.Err(), context.Canceled):
		return answer, ctx.Err()
	case answer == nil && (errors.Is(err, errNoTurn) || errors.Is(ctx.Err(), context.DeadlineExceeded)):
		return nil, errNoTurn
	case ctx.Err() != nil:
		return answer, ctx.Err()
	case answer != nil:
		return answer, err
	case errors.Is(err, kitvaultproc.ErrBusy):
		return nil, ErrBusy
	}
	// Told like the failure of any other request, which carries no mark of a call that did not begin.
	return nil, c.tell(ctx, errors.Unwrap(err))
}

func (c *Client) invokeOnce(ctx context.Context, call Invocation) (*Answer, error) {
	if len(call.Request) > maxCallRequest {
		return nil, &notRunError{kitvaultproc.ErrTooLarge}
	}
	a := &Answer{client: c}
	if end, ok := ctx.Deadline(); ok {
		a.conn, a.hangUp = context.WithDeadline(context.WithoutCancel(ctx), end.Add(deliveryTime))
	} else {
		a.conn, a.hangUp = context.WithCancel(context.WithoutCancel(ctx))
	}
	begun := make(chan struct{})
	watching := context.AfterFunc(ctx, func() { a.giveUp(ctx, begun) })
	defer watching()
	op := opInvoke
	if call.Waits {
		op = opWait
	}
	var err error
	if a.call, err = c.kit().CallLong(a.conn, op, announce(len(call.Request))); err != nil {
		if errors.Is(err, kitvaultproc.ErrNotBegun) {
			a.hangUp()
			return nil, err
		}
		return a, a.lost(err)
	}
	a.lines = bufio.NewReaderSize(a.call, 64<<10)
	if a.id, err = a.lines.ReadString('\n'); err == nil {
		a.id = strings.TrimSpace(a.id)
		close(begun)
		err = a.sendRequest(call.Request)
	}
	if err != nil {
		a.end()
		awaitEnd(ctx)
		return nil, &notRunError{notRunCause(err)}
	}
	outcome, err := a.awaitOutcome(ctx, call.Files)
	a.fileData = nil
	awaitEnd(ctx)
	switch {
	case err == nil:
		a.Outcome = outcome
		return a, nil
	case notRun(err):
		a.end()
		return nil, &notRunError{notRunCause(err)}
	}
	return a, a.lost(err)
}

// giveUp ends the call once ctx ended. The process ends a call at its time limit itself.
func (a *Answer) giveUp(ctx context.Context, begun <-chan struct{}) {
	select {
	case <-begun:
	case <-a.conn.Done():
		return
	case <-time.After(beginTime):
		a.hangUp()
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		if err := a.tell(callRequest{Call: a.id, Cancel: true}); err != nil && !errors.Is(err, ErrNotRunning) {
			a.hangUp() // a successor serves the channel, and only the connection still reaches the call
			return
		}
	}
	select {
	case <-a.conn.Done():
	case <-time.After(deliveryTime):
		a.hangUp()
	}
}

// tell sends the process what only this side knows of the call. A failure needs no answer: the process then ends
// the call with the connection, and writes the entry without the size.
func (a *Answer) tell(req callRequest) error { return a.client.kit().Call(a.conn, opCall, req, nil) }

// lost ends the connection of a call that ended with err before its outcome, and says what that means.
func (a *Answer) lost(err error) error {
	defer a.end()
	locked := false
	locked, a.logged = a.ending(err)
	if locked {
		return ErrLockedDuringCall
	}
	if endedByUpdate(err) {
		return ErrUpdatedDuringCall
	}
	if !errors.Is(err, ErrOutcomeUnknown) {
		err = fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
	}
	return err
}

// ending reads from the end of the connection whether the process locked and what became of the log entry. A
// process that is gone wrote none. One this side hung up on is still there and writes it.
func (a *Answer) ending(err error) (locked bool, logged error) {
	var code *kitvaultproc.Error
	switch {
	case errors.As(err, &code):
		locked, status := readCallEnd(code.Code)
		return locked, logStatus(status)
	case err == io.EOF, a.conn.Err() != nil:
		return false, nil
	case errors.Is(err, ErrOutcomeUnknown):
		return false, err
	}
	return false, fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
}

func logStatus(status string) error {
	if status == "" {
		return nil
	}
	return answerError(&kitvaultproc.Error{Code: status})
}

func (a *Answer) end() {
	a.hangUp()
	if a.call != nil {
		_ = a.call.Close()
	}
}

// Logged tells the process the size of the response the caller wrote, nil for none, and returns once the call is
// in the invocation log: nil, or what invokelog.Flaw finds wrong with the entry. After any other error the entry
// is not there, and the caller writes it. It is called once; without it the entry has no such size.
func (a *Answer) Logged(respBytes *int64) error {
	if a.Outcome == nil {
		return a.logged
	}
	defer a.end()
	timer := time.AfterFunc(deliveryTime, a.hangUp)
	defer timer.Stop()
	_ = a.tell(callRequest{Call: a.id, RespBytes: respBytes})
	status, err := a.lines.ReadString('\n')
	if err == nil {
		return logStatus(strings.TrimSpace(status))
	}
	_, logged := a.ending(err)
	return logged
}
