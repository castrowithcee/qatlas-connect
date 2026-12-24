package vaultproc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"time"

	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

var (
	// ErrBusy reports a tool call the vault process did not run because no slot became free for it.
	ErrBusy = errors.New("the vault process already runs as many calls as it may, so this one did not run; " +
		"try again in a moment")
	// ErrOutcomeUnknown reports a tool call that began, or may have begun, and whose outcome did not arrive. Such
	// a call is never run again by itself.
	ErrOutcomeUnknown = kitvaultproc.ErrOutcomeUnknown
)

// beginTime is how long a call whose caller gave up may still begin. The process may run it already while this side
// does not know yet, and then answers how it ended.
const beginTime = time.Second

// Invoke runs the tool call request in the vault process and returns its outcome, as Execute there returned it.
// Where ctx is canceled, the process ends the call and still answers how it ended; the wait for that is short.
// ErrOutcomeUnknown means that the call may have run; after every other error but one of ctx it did not.
func (c *Client) Invoke(ctx context.Context, request []byte) ([]byte, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	outcome, err := c.invokeOnce(ctx, request)
	if errors.Is(err, kitvaultproc.ErrNotBegun) && errors.Is(err, ErrNotRunning) && c.openedWithMachineKey(ctx) {
		outcome, err = c.invokeOnce(ctx, request)
	}
	switch {
	case err == nil:
		return outcome, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, kitvaultproc.ErrBusy):
		return nil, ErrBusy
	case errors.Is(err, kitvaultproc.ErrNotBegun):
		// Told like the failure of any other request, which carries no such mark.
		return nil, c.tell(ctx, errors.Unwrap(err))
	}
	return nil, err
}

func (c *Client) invokeOnce(ctx context.Context, request []byte) ([]byte, error) {
	connCtx, closeConn := context.WithCancel(context.WithoutCancel(ctx))
	defer closeConn()
	if end, ok := ctx.Deadline(); ok {
		var stop context.CancelFunc
		connCtx, stop = context.WithDeadline(connCtx, end.Add(deliveryTime))
		defer stop()
	}
	begun := make(chan struct{})
	context.AfterFunc(ctx, func() {
		select {
		case <-begun:
		case <-time.After(beginTime):
			closeConn()
		}
	})
	call, err := c.kit().CallLong(connCtx, opInvoke, request)
	close(begun)
	if err != nil {
		return nil, err
	}
	defer call.Close()
	running := context.AfterFunc(ctx, func() {
		// The process ends a call at its time limit itself.
		if errors.Is(ctx.Err(), context.Canceled) {
			_ = call.CloseWrite()
			time.AfterFunc(deliveryTime, closeConn)
		}
	})
	defer running()
	outcome, err := bufio.NewReaderSize(call, 64<<10).ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrOutcomeUnknown, err)
	}
	// A call its time limit ended may answer before the timer of ctx ran, and the caller asks ctx why it ended.
	if end, ok := ctx.Deadline(); ok && !time.Now().Before(end) {
		<-ctx.Done()
	}
	return outcome, nil
}
