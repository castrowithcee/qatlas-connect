package application

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// PanicError reports a call that a panic ended. What the panic said is dropped, since it may hold a secret or
// an answer of the provider. Operation is empty where no tool was reached.
//
// MayHaveChanged is set where the tool changes data: how far the call came is unknown.
type PanicError struct {
	Operation      string
	MayHaveChanged bool
}

func (e *PanicError) Error() string {
	text := "the call ended unexpectedly because of an internal error"
	if e.Operation != "" {
		text = fmt.Sprintf("tool %q ended unexpectedly because of an internal error", e.Operation)
	}
	if e.MayHaveChanged {
		text += "; the change may have been applied, read the current state before repeating it"
	}
	return text
}

// NewPanicError returns the error of a call of descriptor that a panic ended; the zero descriptor is a call
// that reached no tool.
func NewPanicError(descriptor capability.Descriptor) *PanicError {
	return &PanicError{Operation: descriptor.ID,
		MayHaveChanged: descriptor.ID != "" && descriptor.Risk.Effect != capability.EffectRead}
}

// endPanic is deferred itself, since recover works only there, and after the deferred calls that write the log
// and the audit event, so that both see the error.
func endPanic(descriptor *capability.Descriptor, response *InvokeResponse, err *error) {
	if recover() != nil || errors.Is(*err, provider.ErrPanicked) {
		*response, *err = InvokeResponse{}, NewPanicError(*descriptor)
	}
}
