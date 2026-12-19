package approval

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func TestDiffListsAddedAndRemovedCertificates(t *testing.T) {
	approved := vault.Approval{Scope: scopeFixture()}
	approved.Scope.CACertificates = []string{"aa11", "bb22"}
	now := scopeFixture()
	now.CACertificates = []string{"bb22", "cc33"}

	fields := diff(approved, now, "", nil)
	if len(fields) != 1 {
		t.Fatalf("diff() = %+v, want only the certificates", fields)
	}
	got := fieldOf(t, fields, FieldCACertificates)
	if !reflect.DeepEqual(got.Added, []string{"cc33"}) || !reflect.DeepEqual(got.Removed, []string{"aa11"}) ||
		!reflect.DeepEqual(got.Kept, []string{"bb22"}) {
		t.Errorf("certificates change = %+v", got)
	}
	if DirectApprovable(Change{Fields: fields}) {
		t.Error("a certificate change must not be approved by a direct save")
	}
}

func TestDiffWithoutCertificatesReportsNoField(t *testing.T) {
	approved := vault.Approval{Scope: scopeFixture()}
	if fields := diff(approved, scopeFixture(), "", nil); len(fields) != 0 {
		t.Errorf("diff() = %+v, want none", fields)
	}
}
