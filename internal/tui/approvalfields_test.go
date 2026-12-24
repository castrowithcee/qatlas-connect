package tui

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// formScopeFields are the fields of a scope the connection's own form shows, so a save may approve them. Any
// other field, a new one included, must keep the connection open.
//
// The form does not show the temporary tools; the change below only drops one, as a save does with an expired one.
var formScopeFields = []string{"Credential", "Effects", "Targets", "Tools", "Exclude", "Disabled", "ActiveUntil",
	"TemporaryTools"}

// A change of any one field of a scope opens the connection, is named by a field the detail screen shows, and
// is approved by a save only where the form shows it. The fields are read from the type, so one that the
// comparison, the screen or the rule forgets fails here.
func TestEveryScopeFieldIsShownWhenItChanges(t *testing.T) {
	_, cfg, v := newApprovalFixture(t, filepath.Join(t.TempDir(), "qconnect"), rand.Text())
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
			if len(change.Fields) != 1 || !slices.Contains(approvalFieldsOf(change), change.Fields[0].Field) {
				t.Errorf("changed fields = %+v, want one that approvalFieldsOf shows", change.Fields)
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
	case *[]vault.ServiceAddress:
		*value = []vault.ServiceAddress{{Purpose: "send", Address: "smtps://a.example.test:465"}}
	case *[]vault.TemporaryTool:
		*value = []vault.TemporaryTool{{Tool: "other", Until: "2030-01-01T00:00:00Z"}}
	default:
		t.Fatalf("teach this test to change a %s", field.Type())
	}
}

// Each reason the core can give is produced by the core here and must come out in German.
func TestEveryReasonForAnOpenConnectionIsGerman(t *testing.T) {
	useLanguage(t, i18n.German)
	fields := []approval.FieldChange{{Field: approval.FieldEffects}, {Field: approval.FieldTargets}}
	for name, c := range map[string]struct {
		change approval.Change
		want   string
	}{
		"new": {approval.Change{New: true}, textDE[tApprovalNew]},
		"new with certificates": {approval.Change{New: true,
			After: vault.Scope{CACertificates: []string{"digest"}}}, textDE[tApprovalNewCerts]},
		"unnamed": {approval.Change{}, textDE[tApprovalUnnamed]},
		"fields": {approval.Change{Fields: fields}, fmt.Sprintf(textDE[tApprovalChanged],
			approval.FieldEffects+", "+approval.FieldTargets)},
	} {
		if got := openReasonText(manage.StaysOpenReason(c.change)); got != c.want {
			t.Errorf("%s: openReasonText() = %q, want %q", name, got, c.want)
		}
	}
}

// The editor translates by the kind of a reason, so a core sentence that no longer reads like the editor's
// English one leaves the German display as it is.
func TestOpenReasonTranslationIgnoresTheEnglishWording(t *testing.T) {
	useLanguage(t, i18n.German)
	for _, kind := range manage.OpenReasonKinds() {
		id := openReasonTexts[kind]
		english := textEN[id]
		textEN[id] = "reworded"
		t.Cleanup(func() { textEN[id] = english })
		reason := manage.OpenReason{Kind: kind, Fields: []string{approval.FieldTools}}
		want := textDE[id]
		if kind == manage.OpenFields {
			want = fmt.Sprintf(want, approval.FieldTools)
		}
		if got := openReasonText(reason); got != want {
			t.Errorf("kind %d: openReasonText() = %q, want %q", kind, got, want)
		}
	}
}

// A new kind without a text of the core or of the editor fails here.
func TestEveryOpenReasonKindHasBothTexts(t *testing.T) {
	for _, kind := range manage.OpenReasonKinds() {
		reason := manage.OpenReason{Kind: kind, Fields: []string{approval.FieldTools}}
		id, ok := openReasonTexts[kind]
		if !ok || textEN[id] == "" || textDE[id] == "" || reason.String() == "" {
			t.Errorf("kind %d has no text: id %q, core %q", kind, id, reason)
			continue
		}
		useLanguage(t, i18n.English)
		if got := openReasonText(reason); got != reason.String() {
			t.Errorf("kind %d: the editor says %q, the core %q", kind, got, reason)
		}
	}
}
