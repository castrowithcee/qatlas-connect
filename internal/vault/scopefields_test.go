package vault

import (
	"reflect"
	"testing"
	"time"
)

// Every field of a scope but the connection name decides what an approval covers: changing it alone changes the
// fingerprint and leaves a gap no token fills. The fields are read from the type, so a new one that the
// fingerprint or the cover forgets fails here.
func TestEveryScopeFieldIsBoundAndUncovered(t *testing.T) {
	const id = "id-1"
	dir := []string{t.TempDir()}
	base := Scope{Connection: "model", Credential: "c", Provider: "p", Origin: "o", Effects: []string{"read"},
		Targets: []string{"t"}, Tools: []string{"p.read"}, Exclude: []string{"x"}, Paths: dir,
		FilesRead: dir, FilesWrite: dir, Forward: []ForwardSecret{{Name: "f", Fields: []string{"a"}}},
		ActiveUntil: "2030-01-01T00:00:00Z", ServiceAccount: "s", CACertificates: []string{"aa"},
		Addresses: []ServiceAddress{{Purpose: "send", Address: "smtps://a.example.test:465"}},
		// Expired at now: one that runs leaves a gap of its own for every bound that changes.
		TemporaryTools: []TemporaryTool{{Tool: "p.write", Until: "2028-01-01T00:00:00Z", Effects: []string{"update"}}}}
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	ids := map[string]string{"c": id, "other": id}
	token := Token{Name: "agent", Models: []string{"model"}}

	fields := reflect.TypeFor[Scope]()
	for i := range fields.NumField() {
		name := fields.Field(i).Name
		if name == "Connection" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			old, change := base, base
			old.Connection, change.Connection = "work", "work"
			field := reflect.ValueOf(&change).Elem().Field(i)
			if field.IsZero() && field.Kind() != reflect.Bool {
				t.Fatalf("give the base scope a value of %s", name)
			}
			setOther(t, field)
			if Fingerprint(old, id) == Fingerprint(change, id) {
				t.Errorf("the fingerprint does not cover %s", name)
			}
			if field.Kind() == reflect.Bool {
				// A switch widens the connection only on its way back to the value of an ordinary one.
				old, change = change, old
			}
			result, covered, _ := approveWithToken(ids, map[string]Approval{
				"model": {Scope: base, CredentialID: id, Fingerprint: Fingerprint(base, id)},
				"work":  {Scope: old, CredentialID: id, Fingerprint: Fingerprint(old, id)},
			}, token, []Token{token}, []Scope{base, change}, nil, nil, nil, now)
			if len(result.Lapsed) != 0 || len(result.Changes) != 1 {
				t.Fatalf("approveWithToken() = %+v, want the one change judged by the model", result)
			}
			if len(result.Changes[0].Gaps) != 1 || len(covered) != 0 {
				t.Errorf("gaps = %q, covered %d, want one gap for %s", result.Changes[0].Gaps, len(covered), name)
			}
		})
	}
}

// setOther gives a scope field a value that shares nothing with the one it has.
func setOther(t *testing.T, field reflect.Value) {
	t.Helper()
	switch value := field.Addr().Interface().(type) {
	case *string:
		*value = "other"
	case *bool:
		*value = !*value
	case *[]string:
		*value = []string{"other"}
	case *[]ForwardSecret:
		*value = []ForwardSecret{{Name: "other", Fields: []string{"other"}}}
	case *[]ServiceAddress:
		*value = []ServiceAddress{{Purpose: "other", Address: "other"}}
	case *[]TemporaryTool:
		*value = []TemporaryTool{{Tool: "other", Until: "2030-01-01T00:00:00Z"}}
	default:
		t.Fatalf("teach this test to change a %s", field.Type())
	}
}
