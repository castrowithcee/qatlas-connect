package application

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// lateWrites lets a call give up on a handler that ignores the end of its context. Once it did, the
// handler may still run on, so the audit lines it writes through its context are dropped: the call has
// returned and its audit buffer belongs to the caller again.
type lateWrites struct {
	mu    sync.Mutex
	cut   bool
	grace time.Duration
	// ended is closed once the handler returned, where it runs in a goroutine of its own.
	ended chan struct{}
}

// SetAbandonGrace sets how long Invoke waits for a handler to return once the context of the call ended.
// After that it returns without the handler's answer, so the invocation log entry and the audit event are
// written exactly once and the caller can end. Zero, the default, waits for the handler without limit.
func (c *Core) SetAbandonGrace(grace time.Duration) { c.late.grace = grace }

// callHandler runs handler for one Invoke. A call that its context ended returns the cancellation, not the
// provider's account of a connection it did not get to finish.
func (c *Core) callHandler(ctx context.Context, handler capability.Handler, resolved *config.Resolved,
	arguments json.RawMessage) (any, error) {
	if c.late.grace <= 0 {
		return c.canceled(ctx, c.run(ctx, handler, resolved, arguments))
	}
	done, ended := make(chan handled, 1), make(chan struct{})
	c.late.ended = ended
	go func() {
		defer close(ended)
		done <- c.run(ctx, handler, resolved, arguments)
	}()
	select {
	case got := <-done:
		return c.canceled(ctx, got)
	case <-ctx.Done():
	}
	timer := time.NewTimer(c.late.grace)
	defer timer.Stop()
	select {
	case got := <-done:
		return c.canceled(ctx, got)
	case <-timer.C:
	}
	c.late.mu.Lock()
	c.late.cut = true
	c.late.mu.Unlock()
	return nil, ctx.Err()
}

type handled struct {
	value any
	err   error
}

// run recovers here and not only in Invoke, because callHandler may start it in a goroutine of its own.
func (c *Core) run(ctx context.Context, handler capability.Handler, resolved *config.Resolved,
	arguments json.RawMessage) (got handled) {
	defer func() {
		if recover() != nil {
			got = handled{err: provider.ErrPanicked}
		}
	}()
	ctx, bodyPanicked := provider.WatchBodies(ctx)
	ctx, proxyIgnored := provider.WatchIgnoredProxy(ctx)
	value, err := handler(ctx, resolved, c.secrets, c.redactor, arguments)
	if bodyPanicked() {
		return handled{err: provider.ErrPanicked}
	}
	if proxyIgnored() {
		err = provider.NameIgnoredProxy(err)
	}
	return handled{value, err}
}

// canceled replaces the failure of a handler that a cancellation caused. A provider reports it as a
// connection it could not reach, which the log and the audit event must not claim.
func (c *Core) canceled(ctx context.Context, got handled) (any, error) {
	var failure *provider.Error
	if got.err != nil && errors.Is(ctx.Err(), context.Canceled) &&
		(errors.Is(got.err, context.Canceled) || errors.As(got.err, &failure) && failure.Class == provider.ClassUnreachable) {
		return nil, context.Canceled
	}
	return got.value, got.err
}

// lateAuditText and lateReplacedAudit are what the handler's context writes: the audit lines of a handler
// that was given up on are dropped.
func (c *Core) lateAuditText(line string) {
	c.late.mu.Lock()
	defer c.late.mu.Unlock()
	if !c.late.cut {
		c.writeAuditText(line)
	}
}

func (c *Core) lateReplacedAudit(requestID, operation, connection string) {
	c.late.mu.Lock()
	defer c.late.mu.Unlock()
	if !c.late.cut {
		c.writeReplacedAudit(requestID, operation, connection)
	}
}

// auditResult is success, canceled for a call that was cut short, or the code of the failure, the same code
// the diagnostic leads with.
func auditResult(err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, vaultproc.ErrLockedDuringCall) {
		return "canceled"
	}
	return string(ErrorCode(err))
}
