package manage

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// PriorApproval says whether a connection was open under Approvals before the change of a request.
type PriorApproval string

// The states. A request's own change is approved in the same step only for PriorClosed.
const (
	// PriorClosed: the connection was approved as it was configured.
	PriorClosed PriorApproval = "closed"
	// PriorOpen: the connection was open already, or whether it was could not be read. Accepting leaves it open.
	PriorOpen PriorApproval = "open"
	// PriorUnknown: the vault is locked here, so nothing can be said.
	PriorUnknown PriorApproval = "unknown"
)

// encryptedVaultCredential reports whether the connection of cfg reads a credential of an encrypted vault,
// which is what an approval is about.
func (s *Service) encryptedVaultCredential(cfg *config.Config, name string) bool {
	required, _, err := AdminRequired(s.vault())
	if err != nil || !required {
		return false
	}
	scopes, err := approval.VaultScopes(cfg)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(scopes, func(scope vault.Scope) bool { return scope.Connection == name })
}

// priorApproval reports whether the connection is open in d.cfg, the configuration a decision saves from,
// so a change made to it by hand cannot be approved along with the request's own. It is empty when asked is
// false or the connection reads no credential of an encrypted vault. An unreadable state counts as open.
func (s *Service) priorApproval(d *decisionState, asked bool) PriorApproval {
	if !asked || !s.encryptedVaultCredential(d.cfg, d.name) {
		return ""
	}
	state, err := s.vault().State()
	switch {
	case err != nil:
		return PriorOpen
	case state != vault.StateUnlocked:
		return PriorUnknown
	}
	report, err := approval.Pending(d.cfg, s.vault())
	if _, open := OpenChange(report, d.name); err != nil || open {
		return PriorOpen
	}
	return PriorClosed
}

// approveAccepted approves the accepted connection in the same step, unless prior or before, taken from the
// configuration the decision started from, says it was open. A failure is no error of the decision: the connection
// then stays open under Approvals.
func (s *Service) approveAccepted(ctx context.Context, proof AdminProof, before ApprovalSnapshot,
	saved *config.Config, name string, prior PriorApproval, result *RequestDecisionResult) {
	if !s.encryptedVaultCredential(saved, name) {
		return
	}
	if prior == PriorOpen {
		result.Approval = RequestApproval{State: ApprovalStaysOpen, Detail: "the connection was already open before this request", OpenBefore: true}
		return
	}
	if prior != PriorClosed {
		// The vault may have been unlocked since, which still says nothing about the state before.
		result.Approval = RequestApproval{State: ApprovalStaysOpen, Detail: "the vault is not unlocked here"}
		return
	}
	res := ApproveAfterChange(proof, s.vault(), before, saved, name, ApprovalDirectNewlyOpened)
	if slices.Contains(res.Approved, name) {
		result.Approval = RequestApproval{State: ApprovalGranted}
		return
	}
	detail := "the vault is not unlocked here"
	switch {
	case res.DirectNotOpen:
		// Such as a credential with no secret in the vault yet: there is nothing an approval could release.
		return
	case res.CheckErr != nil:
		detail = "the open approvals could not be read: " + res.CheckErr.Error()
	case res.ApproveErr != nil:
		detail = "approving failed: " + res.ApproveErr.Error()
	case res.StayedOpen != "":
		detail = res.StayReason.String()
	}
	result.Approval = RequestApproval{State: ApprovalStaysOpen, Detail: s.redact(detail)}
}
