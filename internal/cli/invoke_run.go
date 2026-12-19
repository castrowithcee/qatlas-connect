package cli

import (
	"bytes"
	"context"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// invokeFlags are the flags of 'qconnect invoke' that shape the request.
type invokeFlags struct {
	args    []string
	confirm bool
	fields  []string
	full    bool
}

// invokeOnce runs the tool id once. An interrupt cancels the call, which still writes its log entry and its
// audit event, and ends the command with exitInterrupted.
func invokeOnce(c *cobra.Command, opts *Options, registry *capability.Registry, id string, flags invokeFlags) error {
	sig, release := opts.interruptContext(c.Context())
	defer release()
	ctx, cancel := context.WithTimeout(sig, invokeTimeout)
	defer cancel()
	arguments, err := invokeArguments(ctx, c, registry, id, flags.args)
	if err != nil {
		return opts.interruptedRead(sig, err)
	}
	core, err := applicationCoreForInvoke(opts, registry, "cli", nil)
	if err != nil {
		return err
	}
	var audit bytes.Buffer
	core.SetAudit(&audit)
	response, err := core.Invoke(ctx, application.InvokeRequest{
		Operation: id, Connection: opts.Connection, Arguments: arguments, Confirmed: flags.confirm,
		Fields: flags.fields, Full: flags.full,
	})
	if err != nil {
		return opts.failedCall(sig, ctx, invokeTimeout, err, registry, id, audit.Bytes())
	}
	if err := writeEnvelope(c.OutOrStdout(), response); err != nil {
		return withAudit(err, audit.Bytes())
	}
	writeAudit(c.ErrOrStderr(), audit.Bytes(), opts.Redactor)
	return nil
}

// failedCall is the error of an invoke that failed with err: a signal ends the command with its own exit
// code, a time limit is a timeout, and the audit event of a completed mutation goes with any of them.
func (o *Options) failedCall(sig, ctx context.Context, limit time.Duration, err error, registry *capability.Registry,
	operation string, audit []byte) error {
	err = withAudit(classifyUserError(endedCall(sig, ctx, limit, err, registry, operation)), audit)
	if sig.Err() != nil {
		return o.interruptExit(err)
	}
	return err
}
