package approval

import (
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// unconfirmedCertificates reports whether change opens its connection for extra certificates nobody agreed
// to for its address: the certificates differ from what was approved, or the connection is new or moved to
// another address and no approval holds exactly these certificates for that address.
func unconfirmedCertificates(change Change, approvals map[string]vault.Approval) bool {
	if slices.ContainsFunc(change.Fields, func(f FieldChange) bool { return f.Field == FieldCACertificates }) {
		return true
	}
	if len(change.After.CACertificates) == 0 {
		return false
	}
	for _, approved := range approvals {
		scope := approved.Scope.Normalized()
		if scope.Origin == change.After.Origin && slices.Equal(scope.CACertificates, change.After.CACertificates) {
			return false
		}
	}
	return true
}
