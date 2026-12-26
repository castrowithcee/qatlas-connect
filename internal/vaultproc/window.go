package vaultproc

import (
	"bufio"
	"context"
	"errors"
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// opTest runs the connection test of a saved connection in the process, for a window of the TUI or the web page.
const opTest = "test-connection"

// testOperation runs Execute for a connection test. It writes no log entry and leaves Executed.Entry aside: the
// window that runs a test itself writes none either.
func (p *process) testOperation() kitvaultproc.LongOperation {
	return kitvaultproc.LongOperation{Group: groupInvoke,
		Handler: func(ctx context.Context, session *kitvaultproc.LongSession, announced []byte) error {
			size, ok := readSize(announced)
			if !ok {
				return errBadBody
			}
			secrets := &CallSecrets{process: p, session: session}
			p.succession.enter(secrets)
			defer p.succession.leave(secrets)
			request, share, err := p.takeRequest(ctx, session, size, func() {
				_, _ = io.WriteString(session, codeAdmitted+"\n")
			})
			if err != nil {
				return endOfCall(ctx, ctx, session, codeCallNotRun)
			}
			defer share.Release()
			executed := p.execute(membudget.With(ctx, share), &Call{VaultDir: p.vaultDir, Test: true, Request: request,
				Secrets: secrets})
			clear(request)
			if secrets.refused {
				return callEndUpdated(codeCallNotRun)
			}
			if locking(ctx, session) {
				return callEnd(true, "")
			}
			_, _ = session.Write(append(executed.Outcome, '\n'))
			return nil
		}}
}

// TestConnection runs a connection test in the vault process and returns what Execute answered. A test only reads,
// so one whose answer is lost says no more than why.
func (c *Client) TestConnection(ctx context.Context, request []byte) ([]byte, error) {
	if err := errors.Join(c.check(), ctx.Err()); err != nil {
		return nil, err
	}
	answer, err := c.testOnce(ctx, request)
	if errors.Is(err, kitvaultproc.ErrNotBegun) && errors.Is(err, ErrNotRunning) && c.openedWithMachineKey(ctx) {
		answer, err = c.testOnce(ctx, request)
	}
	var code *kitvaultproc.Error
	switch {
	case err == nil:
		return answer, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case endedByUpdate(err):
		return nil, ErrUpdatedBeforeCall
	case errors.As(err, &code):
		if locked, _ := readCallEnd(code.Code); locked {
			return nil, ErrLockedBeforeCall
		}
		return nil, errNoTurn
	case errors.Is(err, kitvaultproc.ErrBusy):
		return nil, ErrBusy
	case errors.Is(err, kitvaultproc.ErrNotBegun):
		return nil, c.tell(ctx, errors.Unwrap(err))
	}
	return nil, c.tell(ctx, err)
}

func (c *Client) testOnce(ctx context.Context, request []byte) ([]byte, error) {
	if len(request) > maxCallRequest {
		return nil, kitvaultproc.ErrTooLarge
	}
	call, err := c.kit().CallLong(ctx, opTest, announce(len(request)))
	if err != nil {
		return nil, err
	}
	defer func() { _ = call.Close() }()
	lines := bufio.NewReader(call)
	if _, err := lines.ReadString('\n'); err != nil {
		return nil, err
	}
	if _, err := call.Write(request); err != nil {
		return nil, err
	}
	return lines.ReadBytes('\n')
}
