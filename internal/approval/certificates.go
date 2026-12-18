package approval

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// confirmedTrust holds the extra certificates a person agreed to per address: those of every connection that is
// approved as it is configured now. An approval a connection has moved on from confirms nothing any more.
type confirmedTrust map[string]bool

func confirmedTrustOf(current map[string]candidate, approvals map[string]vault.Approval) confirmedTrust {
	confirmed := confirmedTrust{}
	for name, c := range current {
		if approved, ok := approvals[name]; ok && vault.FingerprintMatches(approved.Fingerprint, c.scope, c.id) {
			confirmed[trustKey(c.scope)] = true
		}
	}
	return confirmed
}

// trustKey is the address of the scope and its extra certificates, which no digest confuses with an address.
func trustKey(scope vault.Scope) string {
	scope = scope.Normalized()
	return strings.Join(append([]string{scope.Origin}, scope.CACertificates...), "\n")
}

// unconfirmed reports whether change opens its connection for extra certificates nobody agreed to for its
// address: the certificates differ from what was approved, or the connection is new or moved to another address
// and no approved connection trusts exactly these certificates for that address. Where neither the certificates
// nor the address changed, the connection's own approval holds them.
func (t confirmedTrust) unconfirmed(change Change) bool {
	changed := func(field string) bool {
		return slices.ContainsFunc(change.Fields, func(f FieldChange) bool { return f.Field == field })
	}
	if changed(FieldCACertificates) {
		return true
	}
	if len(change.After.CACertificates) == 0 || !change.New && !changed(FieldOrigin) {
		return false
	}
	return !t[trustKey(change.After)]
}

// CertificatesConfirmed reports whether the vault unlocked in this process holds an approval of a connection of
// cfg for exactly the address and the extra certificates of resolved, or resolved has no such certificates. A
// read that checks no approval of its own asks it before a secret leaves the vault.
func CertificatesConfirmed(cfg *config.Config, v *vault.Vault, resolved *config.Resolved) (bool, error) {
	scope := secret.ScopeOf(resolved)
	if len(scope.CACertificates) == 0 {
		return true, nil
	}
	approvals, err := v.Approvals()
	if err != nil {
		return false, err
	}
	current, err := candidates(cfg, v)
	if err != nil {
		return false, err
	}
	return confirmedTrustOf(current, approvals)[trustKey(scope)], nil
}
