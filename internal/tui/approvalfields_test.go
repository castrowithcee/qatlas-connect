package tui

import (
	"crypto/rand"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// formScopeFields are the fields of a scope the connection's own form shows, so a save may approve them. Any
// other field, a new one included, must keep the connection open.
var formScopeFields = []string{"Credential", "Effects", "Targets", "Tools", "Exclude", "Disabled", "ActiveUntil"}

// A change of any one field of a scope opens the connection, is named by a field the detail screen shows, and
// is approved by a save only where the form shows it. The fields are read from the type, so one that the
// comparison, the screen or the rule forgets fails here.
func TestEveryScopeFieldIsShownWhenItChanges(t *testing.T) {
	_, cfg, v := newApprovalFixture(t, filepath.Join(t.TempDir(), "qconnect"), rand.Text())
	vaulttest.Unencrypted(t, filepath.Dir(v.Dir()))
	mustNoError(t, v.Set("other", "token-id", rand.Text(), nil))
	report, err := approval.Pending(cfg, v)
	if err != nil || len(report.Open) != 1 {
		t.Fatalf("Pending() = %+v, %v, want the one connection of the fixture", report, err)
	}
	configured := report.Open[0].After

	fields := reflect.TypeFor[vault.Scope]()
	for i := range fields.NumField() {
		name := fields.Field(i).Name
		if name == "Connection" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			approved := configured
			setOtherScopeValue(t, reflect.ValueOf(&approved).Elem().Field(i))
			mustNoError(t, v.Approve([]vault.Scope{approved}))
			report, err := approval.Pending(cfg, v)
			if err != nil || len(report.Open) != 1 {
				t.Fatalf("Pending() = %+v, %v, want the connection open", report, err)
			}
			change := report.Open[0]
			if len(change.Fields) != 1 || !slices.Contains(approvalFields, change.Fields[0].Field) {
				t.Errorf("changed fields = %+v, want one that approvalFields shows", change.Fields)
			}
			if got, want := approval.DirectApprovable(change), slices.Contains(formScopeFields, name); got != want {
				t.Errorf("DirectApprovable() = %v, want %v", got, want)
			}
		})
	}
}

// setOtherScopeValue gives a scope field a value that shares nothing with the one it has.
func setOtherScopeValue(t *testing.T, field reflect.Value) {
	t.Helper()
	switch value := field.Addr().Interface().(type) {
	case *string:
		*value = "other"
	case *bool:
		*value = !*value
	case *[]string:
		*value = []string{"other"}
	case *[]vault.ForwardSecret:
		*value = []vault.ForwardSecret{{Name: "other", Fields: []string{"other"}}}
	default:
		t.Fatalf("teach this test to change a %s", field.Type())
	}
}
