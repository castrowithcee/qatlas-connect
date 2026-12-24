package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// checkDecision refuses, before the passphrase, what the preview of a decision rules out. It narrows in to
// the entries the preview showed, so tools an agent adds to the request while the person types the passphrase
// stay open.
func checkDecision(w io.Writer, svc *manage.Service, in *manage.RequestDecision) error {
	preview, err := svc.PreviewRequestDecision(in.RequestSelection)
	if err != nil {
		return requestFailure(err)
	}
	if preview.Kind == accessrequest.KindCreateConnection {
		if in.Action != manage.RequestDecline {
			return &UsageError{&application.InvalidRequestError{Message: "a request to create a connection " +
				"is accepted by setting the connection up in 'qconnect tui'; here it can only be declined"}}
		}
		return nil // decided as a whole, never per tool
	}
	if in.Action == manage.RequestBlock && preview.Kind == accessrequest.KindRemoveTools {
		return &UsageError{&application.InvalidRequestError{Message: "a request to remove tools is approved or " +
			"declined, not blocked; decline it, or leave it open"}}
	}
	if len(in.Tools) == 0 {
		for _, entry := range preview.Entries {
			in.Tools = append(in.Tools, entry.Tool)
		}
		in.Tools, in.Previewed = append(in.Tools, preview.Dropped...), true
	}
	if in.Action == manage.RequestAccept {
		return checkAcceptMode(w, preview, *in)
	}
	return nil
}

// checkAcceptMode refuses what acceptModeError finds, and otherwise says before the passphrase is asked what a
// limited time offers and until when, which tools below a prefix stay out, and whether the change is approved in
// the same step. It promises the approval only when the connection is known not to be open already.
func checkAcceptMode(w io.Writer, p manage.RequestPreview, in manage.RequestDecision) error {
	if err := acceptModeError(p, in.Mode); err != nil {
		return err
	}
	if in.Mode == manage.AcceptTemporary && len(p.Entries) > 0 {
		entries := make([]string, len(p.Entries))
		for i, entry := range p.Entries {
			entries[i] = entry.Tool
		}
		fmt.Fprintf(w, "qconnect: accepting now offers %s on connection %s until %s; every other tool stays as it is\n",
			strings.Join(entries, ", "), p.Connection, manage.LimitText(manage.LimitEnd(p.At, in.Span)))
	}
	if len(p.Uncovered) > 0 {
		fmt.Fprintf(w, "qconnect: a prefix leaves out %s; a request has to name each by its exact ID\n",
			strings.Join(p.Uncovered, ", "))
	}
	if !p.ApprovalExpected {
		return nil
	}
	switch p.Prior {
	case manage.PriorOpen:
		fmt.Fprintf(w, "qconnect: connection %s is already open for approval, not only through this change; "+
			"it stays open after accepting, review it with 'qconnect vault approve'\n", p.Connection)
	case manage.PriorUnknown:
		fmt.Fprintf(w, "qconnect: the vault is locked, so whether connection %s is already open for approval is not known; "+
			"the change is approved in the same step only if it is not\n", p.Connection)
	default:
		fmt.Fprintf(w, "qconnect: the change to connection %s is approved in the same step\n", p.Connection)
	}
	return nil
}
