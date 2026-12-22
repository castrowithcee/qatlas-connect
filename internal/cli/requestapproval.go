package cli

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// checkDecision refuses, before the passphrase, what the preview of a decision rules out. It returns the
// selection with the entries the preview showed, so tools an agent adds to the request while the person types
// the passphrase stay open.
func checkDecision(w io.Writer, svc *manage.Service, sel manage.RequestSelection, action manage.RequestAction,
	mode manage.AcceptMode) (manage.RequestSelection, error) {
	preview, err := svc.PreviewRequestDecision(sel)
	if err != nil {
		return sel, requestFailure(err)
	}
	if preview.Kind == accessrequest.KindCreateConnection {
		if action != manage.RequestDecline {
			return sel, &UsageError{&application.InvalidRequestError{Message: "a request to create a connection " +
				"is accepted by setting the connection up in 'qconnect tui'; here it can only be declined"}}
		}
		return sel, nil // decided as a whole, never per tool
	}
	if action == manage.RequestBlock && preview.Kind == accessrequest.KindRemoveTools {
		return sel, &UsageError{&application.InvalidRequestError{Message: "a request to remove tools is approved or " +
			"declined, not blocked; decline it, or leave it open"}}
	}
	if len(sel.Tools) == 0 {
		for _, entry := range preview.Entries {
			sel.Tools = append(sel.Tools, entry.Tool)
		}
		sel.Tools, sel.Previewed = append(sel.Tools, preview.Dropped...), true
	}
	if action == manage.RequestAccept {
		return sel, checkAcceptMode(w, preview, mode)
	}
	return sel, nil
}

// checkAcceptMode refuses what acceptModeError finds, and otherwise says before the passphrase is asked
// whether the change is approved in the same step. It promises the approval only when the connection is
// known not to be open already.
func checkAcceptMode(w io.Writer, p manage.RequestPreview, mode manage.AcceptMode) error {
	if err := acceptModeError(p, mode); err != nil || !p.ApprovalExpected {
		return err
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
