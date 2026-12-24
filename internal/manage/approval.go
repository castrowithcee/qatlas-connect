package manage

import (
	"context"
	"errors"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// ApprovalPolicy says which connections a management surface lets ApproveAfterChange approve after a change.
// Approving is a security decision, so every surface names its policy; the core never picks one for it.
type ApprovalPolicy int

const (
	// ApprovalNone approves nothing. A surface that leaves the decision to a person uses it explicitly.
	ApprovalNone ApprovalPolicy = iota
	// ApprovalDirectOnly approves only the connection the change saved directly by name, and only when the
	// connection's own form shows everything that opened it. Other connections the change opened stay open.
	ApprovalDirectOnly
	// ApprovalSweepNewlyOpened approves every connection the change newly opened, the direct one included,
	// judged against the ApprovalSnapshot taken before it. One that was open before stays open, and so does one
	// that was there before and reads the vault for the first time.
	// Like every policy it leaves a change of extra certificates open (see ApproveConsented).
	ApprovalSweepNewlyOpened
	// ApprovalDirectNewlyOpened is ApprovalSweepNewlyOpened for the connection the change saved directly by name
	// alone. It suits a form that shows only part of a connection: whatever was open before stays open.
	ApprovalDirectNewlyOpened
)

// ApprovalSnapshot is what approval.Pending finds about a configuration, in an encrypted and unlocked vault
// only, captured before a change. It is the starting point ApprovalSweepNewlyOpened compares with.
type ApprovalSnapshot struct {
	report approval.Report
	ok     bool
	// unread holds the connections of the configuration that read no secret of the vault: they use a credential
	// kept elsewhere, or one the vault had no entry for yet. They were not open for that reason only, so that
	// they read the vault now is no sign that anyone saw them.
	unread map[string]bool
}

// Valid reports whether the snapshot has something to compare with. It does not for a missing vault
// handle, an unreadable vault state, a vault that exists without a passphrase (it approves nothing,
// whatever the change does), a locked vault (nothing here unlocks it merely to compare), and a failed
// check. It does for a vault that does not exist yet: nothing is open before it exists either, so a change
// that creates and encrypts the vault in one step can still tell what it newly opened.
func (s ApprovalSnapshot) Valid() bool { return s.ok }

// SnapshotApprovals captures the approvals of cfg in v right now.
func SnapshotApprovals(v *vault.Vault, cfg *config.Config) ApprovalSnapshot {
	if v == nil {
		return ApprovalSnapshot{}
	}
	state, err := v.State()
	if err != nil {
		return ApprovalSnapshot{}
	}
	if state == vault.StateAbsent {
		return ApprovalSnapshot{ok: true, unread: readingNoVault(cfg, nil)}
	}
	if state != vault.StateUnlocked {
		return ApprovalSnapshot{}
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		return ApprovalSnapshot{}
	}
	return ApprovalSnapshot{report: report, ok: true, unread: readingNoVault(cfg, v)}
}

// readingNoVault returns the connections of cfg that read no entry of v, all of them for a nil v.
func readingNoVault(cfg *config.Config, v *vault.Vault) map[string]bool {
	out := map[string]bool{}
	if cfg == nil {
		return out
	}
	for name, connection := range cfg.Connections {
		if v != nil && cfg.Credentials[connection.Credential].Type == config.CredentialTypeVault {
			if _, ok, err := v.CredentialID(connection.Credential); err == nil && ok {
				continue
			}
		}
		out[name] = true
	}
	return out
}

// ApprovalResult is the outcome of ApproveAfterChange. Failing to approve never undoes the change that
// already succeeded, so failures are reported here and never as an error of the change.
type ApprovalResult struct {
	// Approved lists the connections approved, sorted.
	Approved []string
	// StayedOpen names the direct connection that was left open because something else than this change opened
	// it, or a reason its own form never shows; "" when it was not left open. StayReason is the reason,
	// and ForwardChanged says the reason is a changed release of payload secrets, which only an
	// explicit approval releases.
	StayedOpen     string
	StayReason     OpenReason
	ForwardChanged bool
	// FirstVaultRead says StayedOpen is open because it reads the vault for the first time through this change:
	// what else it may do was never up for approval.
	FirstVaultRead bool
	// DirectNotOpen says that the direct connection was compared and is not open, so there was nothing to approve.
	DirectNotOpen bool
	// CertificatesOpen lists the connections, the direct one included, that the change opened and that stay
	// open because nobody agreed to the extra certificates of their service yet.
	CertificatesOpen []string
	// SecretStored lists the connections other than the direct one that stay open because their credential
	// reads the vault for the first time through the change, which nobody saw them with, sorted.
	SecretStored []string
	// CheckErr is set when the open connections could not be determined; nothing was approved then.
	CheckErr error
	// ApproveErr is set when approving failed; nothing was approved then. Neither error carries a secret.
	ApproveErr error
}

// ApproveAfterChange approves connections in v after a change that already succeeded, by policy. candidate
// is the configuration as saved; before is the snapshot taken before the change (used by
// ApprovalSweepNewlyOpened and ApprovalDirectNewlyOpened); direct names the connection saved directly by name, "" for none.
//
// ApprovalSweepNewlyOpened approves every connection open now that was not open in before, except one that
// existed then without reading the vault, and nothing when before is not Valid. ApprovalDirectOnly approves only the direct connection, only in an unlocked vault, and
// unless it is open for a reason the form never showed (see approval.DirectApprovable); it ignores before.
// Neither approves a direct connection whose release of payload secrets changed. A direct connection that
// stays open is named in the result with the reason.
//
// No policy approves a change no field names (see approval.Change.Unnamed), nor a connection for extra
// certificates nobody agreed to (see approval.Change.UnconfirmedCertificates): that needs the answer to a
// question, see ApproveConsented.
func ApproveAfterChange(proof AdminProof, v *vault.Vault, before ApprovalSnapshot,
	candidate *config.Config, direct string, policy ApprovalPolicy) ApprovalResult {
	if err := demandProof(v, proof); err != nil {
		return ApprovalResult{ApproveErr: err}
	}
	return approveAfterChange(v, candidate, approvalRule{before: before, direct: direct, policy: policy})
}

// approvalRule decides which open connections a change approves.
type approvalRule struct {
	before ApprovalSnapshot
	direct string
	policy ApprovalPolicy
	// consent is what a person agreed to about extra certificates, nil for nothing.
	consent *CertificateConsent
	// agreed is what a person agreed to in this process before direct was saved, nil for nothing.
	agreed *agreedTrust
}

// applies reports whether the rule can approve anything in v at all.
func (r approvalRule) applies(v *vault.Vault) bool {
	switch {
	case v == nil:
		return false
	case r.policy == ApprovalSweepNewlyOpened, r.policy == ApprovalDirectNewlyOpened:
		return r.before.ok
	case r.policy == ApprovalDirectOnly && r.direct != "":
		state, err := v.State()
		return err == nil && state == vault.StateUnlocked
	}
	return false
}

// directApproves reports whether the rule approves c, the open change of the direct connection.
func (r approvalRule) directApproves(c approval.Change) bool {
	if releaseChanged(c) || c.Unnamed() || c.UnconfirmedCertificates && !r.agreed.holds(c.After) {
		return false
	}
	if r.policy == ApprovalDirectOnly {
		return approval.DirectApprovable(c)
	}
	_, wasOpen := OpenChange(r.before.report, r.direct)
	return !wasOpen && !r.before.unread[r.direct]
}

// decide sorts the open change c into res, and reports whether it is to be approved.
func (r approvalRule) decide(c approval.Change, res *ApprovalResult) bool {
	isDirect := r.direct != "" && c.Connection == r.direct
	if !isDirect && r.policy != ApprovalSweepNewlyOpened {
		return false
	}
	if r.consent.covers(c, r.before.report) {
		return true
	}
	if isDirect {
		if r.directApproves(c) {
			return true
		}
		// This save is not what opened it, or its form never showed the reason: only an explicit approval may
		// release it.
		res.StayedOpen, res.StayReason, res.ForwardChanged = c.Connection, StaysOpenReason(c), releaseChanged(c)
		res.FirstVaultRead = r.before.unread[c.Connection]
	} else if _, wasOpen := OpenChange(r.before.report, c.Connection); wasOpen {
		return false
	} else if r.before.unread[c.Connection] {
		// A secret that now comes from the vault shows nothing of where the connection sends it.
		res.SecretStored = append(res.SecretStored, c.Connection)
		return false
	}
	if c.UnconfirmedCertificates {
		res.CertificatesOpen = append(res.CertificatesOpen, c.Connection)
		return false
	}
	return !isDirect && !c.Unnamed()
}

func approveAfterChange(v *vault.Vault, candidate *config.Config,
	rule approvalRule) ApprovalResult {
	var res ApprovalResult
	if !rule.applies(v) {
		return res
	}
	report, err := approval.Pending(candidate, v)
	if err != nil {
		res.CheckErr = err
		return res
	}
	if rule.direct != "" {
		_, open := OpenChange(report, rule.direct)
		res.DirectNotOpen = !open
	}
	var names []string
	for _, c := range report.Open {
		if rule.decide(c, &res) {
			names = append(names, c.Connection)
		}
	}
	if len(names) == 0 {
		return res
	}
	approved, err := approval.Approve(candidate, v, names)
	if err != nil {
		res.ApproveErr = err
		return res
	}
	res.Approved = approved
	return res
}

// OpenChange is the change report holds for name, and whether it held one at all (name was open).
func OpenChange(report approval.Report, name string) (approval.Change, bool) {
	for _, c := range report.Open {
		if c.Connection == name {
			return c, true
		}
	}
	return approval.Change{}, false
}

// OpenReasonKind says why a connection stays open.
type OpenReasonKind int

const (
	// OpenNone is no reason: the connection was not left open.
	OpenNone OpenReasonKind = iota
	OpenNew
	OpenNewCertificates
	OpenUnnamed
	OpenFields
	openReasonEnd
)

// OpenReasonKinds lists every kind that is a reason, so a surface can check that it words each one.
func OpenReasonKinds() []OpenReasonKind {
	var kinds []OpenReasonKind
	for k := OpenNone + 1; k < openReasonEnd; k++ {
		kinds = append(kinds, k)
	}
	return kinds
}

// OpenReason is why a connection stays open. Fields names what changed, for OpenFields only.
type OpenReason struct {
	Kind   OpenReasonKind
	Fields []string
}

// String is the English wording, the one source for the CLI, JSON and web.
func (r OpenReason) String() string {
	switch r.Kind {
	case OpenNew:
		return "new connection, not yet approved"
	case OpenNewCertificates:
		return "new connection that trusts extra certificates, not yet approved"
	case OpenUnnamed:
		return "changed in a way no field names"
	case OpenFields:
		return strings.Join(r.Fields, ", ") + " changed"
	}
	return ""
}

// StaysOpenReason is the reason change stays open.
func StaysOpenReason(c approval.Change) OpenReason {
	if c.New && len(c.After.CACertificates) > 0 {
		return OpenReason{Kind: OpenNewCertificates}
	}
	if c.New {
		return OpenReason{Kind: OpenNew}
	}
	if c.Unnamed() {
		return OpenReason{Kind: OpenUnnamed}
	}
	fields := make([]string, len(c.Fields))
	for i, f := range c.Fields {
		fields[i] = f.Field
	}
	return OpenReason{Kind: OpenFields, Fields: fields}
}

// releaseChanged reports whether an approved connection's release of payload secrets differs from what was
// approved. Such a change is a decision of its own: no save approves it in passing, not even the connection's
// own form, which shows the list but not what each listed credential's fields mean for an approval. A
// connection that was never approved is new, and a person creating it has chosen its release.
func releaseChanged(c approval.Change) bool {
	if c.New {
		return false
	}
	for _, f := range c.Fields {
		if f.Field == approval.FieldForward {
			return true
		}
	}
	return false
}

// EncryptApproval is the outcome of ApproveOnEncrypt.
type EncryptApproval struct {
	// Approved lists the connections approved, sorted.
	Approved []string
	// ConfigErr is set when the configuration could not be read; nothing was approved then. A configuration
	// that does not exist yet is not an error: there is nothing to approve.
	ConfigErr error
	// ApproveErr is set when approving failed; nothing was approved then.
	ApproveErr error
	// Certificates is what CheckCertificates found; the connections of a check that did not pass stay open.
	Certificates []CertificateCheck
}

// ApproveOnEncrypt approves every connection that reads a secret the vault v just encrypted, since the
// passphrase was proven a moment ago: from now on the vault hands a secret only to a connection it approved
// as it is configured now. A connection that would trust extra certificates is approved only when
// CheckCertificates finds them in order, on the very configuration that is approved. load reads the saved
// configuration. A configuration that cannot be read approves nothing and is reported, and the encryption
// stands.
func ApproveOnEncrypt(ctx context.Context, proof AdminProof, v *vault.Vault,
	load func() (*config.Config, error)) EncryptApproval {
	var res EncryptApproval
	if v == nil || load == nil {
		return res
	}
	if err := demandProof(v, proof); err != nil {
		res.ApproveErr = err
		return res
	}
	cfg, err := load()
	var missing *config.NotFoundError
	switch {
	case errors.As(err, &missing):
		return res
	case err != nil:
		res.ConfigErr = err
		return res
	}
	// The ids a migration could not record while the vault had no passphrase. They are only hints, so a failure
	// changes nothing here.
	_, _, _ = v.RecordCredentialIDs(vaultCredentialIDs(cfg))
	report, err := approval.Pending(cfg, v)
	if err != nil {
		res.ApproveErr = err
		return res
	}
	res.Certificates = CheckCertificates(ctx, cfg, report.Open)
	held := HeldByCertificates(res.Certificates)
	var names []string
	for _, c := range report.Open {
		if !held[c.Connection] {
			names = append(names, c.Connection)
		}
	}
	// No name at all would approve every open connection.
	if len(names) == 0 {
		return res
	}
	approved, err := approval.Approve(cfg, v, names)
	if err != nil {
		res.ApproveErr = err
		return res
	}
	res.Approved = approved
	return res
}
