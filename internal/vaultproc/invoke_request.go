package vaultproc

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// The kit takes the request of a long operation into memory before its handler runs. The request of a tool call is
// therefore only the length of what the client asks for. The client sends that as data once the process has memory
// for it (codeAdmitted), and the call begins when the process has all of it.

const (
	// callMemory is what the arguments, uploads and answers of all calls may hold together as raw bytes, see
	// membudget. Decoded they take up to twenty times as much. It holds the largest request twice.
	callMemory = 16 << 20
	// largestAnswer is the largest answer a tool reads.
	largestAnswer = 64 << 20
	// softMemory is from where on the garbage collector works harder. With it and callMemory the process stays
	// below MemoryLimit under the loads the tests measure.
	softMemory = 384 << 20
	// MemoryLimit is what a vault process that runs tool calls takes at most, so a system with 1 GiB has room for it.
	MemoryLimit = 512 << 20
	// codeAdmitted is the line that asks a client for its request, and codeCallNotRun the end of a call that never
	// began.
	codeAdmitted   = "admitted"
	codeCallNotRun = "call-not-run"
)

// announce is the request of the long operation for a call of size bytes, readSize the reverse of it.
func announce(size int) []byte { return strconv.AppendInt(nil, int64(size), 10) }

func readSize(announced []byte) (int64, bool) {
	if len(announced) == 0 {
		return 0, true
	}
	size, err := strconv.ParseInt(string(announced), 10, 64)
	return size, err == nil && size >= 0 && size <= maxCallRequest
}

// takeRequest waits for memory for a request of size bytes and reads it from the client. After an error the call
// has not begun and holds nothing. The caller releases the share.
func (p *process) takeRequest(ctx context.Context, session io.Reader, size int64, admitted func()) (request []byte,
	share *membudget.Share, err error) {
	if share, err = p.memory.Admit(ctx, size); err != nil {
		return nil, nil, err
	}
	admitted()
	request = make([]byte, size)
	if _, err = io.ReadFull(session, request); err == nil {
		err = ctx.Err()
	}
	if err != nil {
		clear(request)
		share.Release()
		return nil, nil, err
	}
	return request, share, nil
}

// notRunError is why a call did not begin.
type notRunError struct{ cause error }

func (e *notRunError) Error() string        { return e.cause.Error() }
func (e *notRunError) Unwrap() error        { return e.cause }
func (e *notRunError) Is(target error) bool { return target == kitvaultproc.ErrNotBegun }

// errNoTurn reports a call whose time ended before the process began it, for want of a slot or of memory.
var errNoTurn = &toldError{text: "the vault process was busy with other calls until the time limit of this one, so " +
	"it did not run; try again in a moment", errs: []error{ErrBusy, context.DeadlineExceeded}}

// sendRequest sends the request once the process admits it. An error means that the call did not begin.
func (a *Answer) sendRequest(request []byte) error {
	if _, err := a.lines.ReadString('\n'); err != nil {
		return err
	}
	if _, err := a.call.Write(request); err != nil {
		if _, ended := a.lines.ReadString('\n'); ended != nil {
			return ended // says why
		}
		return err
	}
	return nil
}

// notRunCause is why a call did not begin whose process answered err in place of its outcome.
func notRunCause(err error) error {
	var code *kitvaultproc.Error
	if !errors.As(err, &code) {
		if cause := errors.Unwrap(err); cause != nil && errors.Is(err, ErrOutcomeUnknown) {
			return cause // the process did not know that the call had not begun
		}
		return err
	}
	if locked, _ := readCallEnd(code.Code); locked {
		return ErrLockedBeforeCall
	}
	if endedByUpdate(err) {
		return ErrUpdatedBeforeCall
	}
	return errNoTurn
}

// notRun reports whether err, which came in place of an outcome, says that the call never began.
func notRun(err error) bool {
	var code *kitvaultproc.Error
	if !errors.As(err, &code) {
		return false
	}
	_, status := readCallEnd(code.Code)
	return status == codeCallNotRun
}

// awaitEnd waits for the end of ctx where its time is over but its timer did not run yet: a caller asks ctx why a
// call ended.
func awaitEnd(ctx context.Context) {
	if end, ok := ctx.Deadline(); ok && !time.Now().Before(end) {
		<-ctx.Done()
	}
}
