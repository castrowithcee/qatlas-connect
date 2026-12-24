package makeapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// A refused hook deletion names a scenario outside the scenario allow-list by its ID only.
func TestRefusedHookDeletionNamesOnlyAllowedScenarios(t *testing.T) {
	const listed = `[{"id":10,"name":"Listed"},{"id":11,"name":"Unlisted"}]`
	for name, tt := range map[string]struct {
		targets []string
		names   map[int64]string
	}{
		"scenario":     {[]string{"scenario/10"}, map[int64]string{10: "Listed", 11: ""}},
		"unrestricted": {nil, map[int64]string{10: "Listed", 11: "Unlisted"}},
	} {
		t.Run(name, func(t *testing.T) {
			var calls []call
			serve(t, &calls, func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodDelete {
					return jsonResponse(400, `{"detail":{"scenarios":`+listed+`}}`), nil
				}
				return jsonResponse(200, `{"hook":`+hookJSONOf(hookID, ownTeam, ownScenario, "Hook")+`}`), nil
			})
			reads := 0
			red := &redact.Redactor{}
			resolved := resolvedConnection(append([]string{"team/" + itoa64(ownTeam)}, tt.targets...)...)
			_, handler, _ := registry(t).Lookup(hooksDelete.ID)
			result, err := handler(context.Background(), resolved, resolver(red, &reads), red,
				json.RawMessage(`{"hook_id":`+itoa64(hookID)+`}`))
			got, ok := result.(*HookDeletion)
			if err != nil || !ok || len(got.Scenarios) != len(tt.names) {
				t.Fatalf("result = %+v, %v", result, err)
			}
			for _, s := range got.Scenarios {
				if s.Name != tt.names[s.ID] {
					t.Errorf("scenario %d is named %q, want %q", s.ID, s.Name, tt.names[s.ID])
				}
			}
		})
	}
}
