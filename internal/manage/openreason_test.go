package manage

import (
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The CLI, JSON and web print these sentences, so their wording is a contract.
func TestStaysOpenReasonWording(t *testing.T) {
	fields := []approval.FieldChange{{Field: approval.FieldEffects}, {Field: approval.FieldTargets}}
	for want, change := range map[string]approval.Change{
		"new connection, not yet approved": {New: true},
		"new connection that trusts extra certificates, not yet approved": {New: true,
			After: vault.Scope{CACertificates: []string{"digest"}}},
		"changed in a way no field names": {},
		"effects, targets changed":        {Fields: fields},
	} {
		if got := StaysOpenReason(change).String(); got != want {
			t.Errorf("StaysOpenReason() = %q, want %q", got, want)
		}
	}
}
