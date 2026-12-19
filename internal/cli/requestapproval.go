package cli

import (
	"fmt"
	"io"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// checkAcceptMode refuses what acceptModeError finds, and otherwise says before the passphrase is asked
// whether the change is approved in the same step. It promises the approval only when the connection is
// known not to be open already.
func checkAcceptMode(w io.Writer, svc *manage.Service, sel manage.RequestSelection, mode manage.AcceptMode) error {
	p, err := svc.PreviewRequestDecision(sel)
	if err != nil {
		return requestFailure(err)
	}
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
