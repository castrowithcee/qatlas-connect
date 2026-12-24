package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-kit/cobracli"
)

// waitOnce runs the waiting tool id until its wait ends. An interrupt cancels the call, which still writes
// its log entry and its audit event, and ends the command with exitInterrupted and no result.
func waitOnce(c *cobra.Command, opts *Options, registry *capability.Registry, id string, flags waitFlags) error {
	if err := checkInvokeFormat(c, opts); err != nil {
		return err
	}
	options := capability.WaitOptions{Limit: flags.timeout, Interval: flags.interval}
	if err := checkWait(registry, id, options); err != nil {
		return err
	}
	sig, release := opts.interruptContext(c.Context())
	defer release()
	// Reading the arguments keeps the limit of an invoke; only the wait itself is longer.
	readCtx, stop := context.WithTimeout(sig, invokeTimeout)
	arguments, err := invokeArguments(readCtx, c, registry, id, flags.args)
	stop()
	if err != nil {
		return opts.interruptedRead(sig, err)
	}
	limit := flags.timeout + waitGrace
	ctx, cancel := context.WithTimeout(sig, limit)
	defer cancel()
	core, err := applicationCoreForInvoke(opts, registry, "cli", nil)
	if err != nil {
		return err
	}
	var audit bytes.Buffer
	core.SetAudit(&audit)
	response, err := core.Invoke(capability.WithWait(ctx, options),
		application.InvokeRequest{Operation: id, Connection: opts.Connection, Arguments: arguments})
	if err != nil {
		return opts.failedCall(sig, ctx, limit, err, registry, id, audit.Bytes())
	}
	if err := writeEnvelope(c.OutOrStdout(), response); err != nil {
		return withAudit(err, audit.Bytes())
	}
	writeAudit(c.ErrOrStderr(), audit.Bytes(), opts.Redactor)
	return waitExit(id, response)
}

// checkWait refuses a wait with options for the tool id, unless it is a tool that waits.
func checkWait(registry *capability.Registry, id string, options capability.WaitOptions) error {
	if options.Limit <= 0 || options.Limit > maxWaitTimeout {
		return &UsageError{fmt.Errorf("--timeout must be longer than zero and at most %s", maxWaitTimeout)}
	}
	if options.Interval < minWaitInterval {
		return &UsageError{fmt.Errorf("--interval must be at least %s", minWaitInterval)}
	}
	if descriptor, _, ok := registry.Lookup(id); ok && !descriptor.Waits {
		return &UsageError{fmt.Errorf("tool %s does not wait; run it with 'qconnect invoke'", id)}
	}
	return nil
}

// waitExit turns the member result of a wait's answer into the exit code.
func waitExit(id string, response application.InvokeResponse) error {
	var outcome struct {
		Result string `json:"result"`
	}
	_ = json.Unmarshal(response.Result, &outcome)
	code, known := waitResultCodes[outcome.Result]
	if !known {
		return fmt.Errorf("tool %s ended its wait with the result %q, which this command does not know",
			id, outcome.Result)
	}
	if code == exitOK {
		return nil
	}
	// The tool's own answer is the result already written; the code alone tells the outcome.
	exit, err := cobracli.NewExit(code, nil)
	if err != nil {
		return err
	}
	return exit
}
