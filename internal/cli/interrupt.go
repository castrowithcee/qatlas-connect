package cli

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/cobracli"
)

// exitInterrupted is the exit code of a command that a signal ended. 3 through 6 belong to 'qconnect wait'.
const exitInterrupted = 7

// interruptGrace is how long a call may outlast the signal that ended it. A provider that ignores its
// context then no longer holds the program up. It is a variable only so a test can shorten it.
var interruptGrace = 5 * time.Second

// interruptContext returns a context that the first interrupt or termination signal ends. That signal also
// gives the handling back to the system, so a second one ends the program at once.
func (o *Options) interruptContext(parent context.Context) (context.Context, context.CancelFunc) {
	if o.interrupt != nil {
		return o.interrupt(parent)
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}

// interruptedEnding is how a call ends that a signal cut short.
var interruptedEnding = ending{
	bare: "the call was interrupted", retry: "try again", interrupted: true,
}

// lostEnding is how a call ends whose vault process ended, locked or handed the vault over during it. waits is
// set for a tool that waits.
func lostEnding(err error, waits bool) ending {
	how := ending{bare: "the vault process ended during the call", retry: "try again", interrupted: true}
	if errors.Is(err, vaultproc.ErrLockedDuringCall) {
		how.bare = "the vault was locked during the call"
	}
	if errors.Is(err, vaultproc.ErrUpdatedDuringCall) {
		how.bare, how.updated = "an update of qconnect ended the call", true
		if waits {
			how.bare, how.retry = "an update of qconnect ended the wait before its result", "start the wait again"
		}
	}
	return how
}

// endedCall explains why an invoke ended early: a signal (sig), the limit of its context, or the end of the vault
// process that ran it. Any other error, and a nil one, stays as it is.
func endedCall(sig, ctx context.Context, limit time.Duration, err error, registry *capability.Registry,
	operation string) error {
	switch {
	case err == nil:
		return nil
	case sig.Err() != nil:
		return endedEarly(err, interruptedEnding, registry, operation)
	case errors.Is(err, vaultproc.ErrBusy) && errors.Is(err, context.DeadlineExceeded):
		return &deadlineError{err: err} // the call never began, so nothing needs reading before another try
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return pastDeadline(err, limit, registry, operation)
	case errors.Is(err, vaultproc.ErrOutcomeUnknown):
		descriptor, _, _ := registry.Lookup(operation)
		return endedEarly(err, lostEnding(err, descriptor.Waits), registry, operation)
	}
	return err
}

// interruptExit is the error of a command that a signal ended: its diagnostic with the exit code
// exitInterrupted, which the kit keeps apart from the codes of an error.
func (o *Options) interruptExit(err error) error {
	exit, exitErr := cobracli.NewExit(exitInterrupted, failureFor(err, o.Format, o.Redactor))
	if exitErr != nil {
		return exitErr
	}
	return exit
}

// interruptedRead is the error of a command that a signal ended while it read its arguments, or err where
// none did. Nothing ran then, so nothing needs reading before another try.
func (o *Options) interruptedRead(sig context.Context, err error) error {
	if sig.Err() == nil {
		return err
	}
	return o.interruptExit(errors.New("interrupted while reading the arguments"))
}
