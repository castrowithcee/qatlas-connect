package invokelog

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-kit/auditlog"
)

// UnsignedError reports an entry that was written, only without a check value, because Err kept the
// writer that would have signed it from doing so. The entry is in the log and chained like any other; the
// caller reports the reason as a warning.
type UnsignedError struct{ Err error }

func (e *UnsignedError) Error() string { return e.Err.Error() }

func (e *UnsignedError) Unwrap() error { return e.Err }

// RetentionError reports an entry that was written while an expired day file could not be removed.
type RetentionError = auditlog.RetentionError

// Flaw returns what is wrong with an entry that is in the log although Append returned err, worded to follow
// "logged, but". It is nil where Append succeeded and where the entry might not be in the log.
func Flaw(err error) error {
	var unsigned *UnsignedError
	var retention *RetentionError
	switch {
	case errors.As(err, &unsigned):
		return fmt.Errorf("unsigned: %w", err)
	case errors.As(err, &retention):
		return fmt.Errorf("expired log files could not be removed: %w", retention.Err)
	}
	return nil
}
