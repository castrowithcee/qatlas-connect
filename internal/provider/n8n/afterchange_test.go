package n8n

import (
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// A read that fails after n8n accepted the change must not look like a change that never happened.
func TestFailureAfterAnAcceptedWorkflowChangeIsUncertain(t *testing.T) {
	misplaced := func() (*http.Response, error) {
		return jsonResponse(200, workflowJSONOf(ownWorkflow, "W", foreignProject)), nil
	}
	failing := func(status int) func() (*http.Response, error) {
		return func() (*http.Response, error) { return jsonResponse(status, `{}`), nil }
	}
	update := `{"workflow_id":"` + ownWorkflow + `"` + updateBody
	only := `{"workflow_id":"` + ownWorkflow + `"}`
	for _, tt := range []struct {
		name, tool, connection, arguments string
		reread                            func() (*http.Response, error)
		class                             provider.Class
	}{
		{"create 500", workflowsCreate.ID, "open", minimalCreateArguments(""), failing(500), provider.ClassProviderError},
		{"create 403", workflowsCreate.ID, "open", minimalCreateArguments(""), failing(403), provider.ClassPermission},
		{"update 500", workflowsUpdate.ID, "open", update, failing(500), provider.ClassProviderError},
		{"update 403", workflowsUpdate.ID, "open", update, failing(403), provider.ClassPermission},
		{"update misplaced", workflowsUpdate.ID, "project", update, misplaced, provider.ClassProviderError},
		{"activate 500", workflowsActivate.ID, "open", only, failing(500), provider.ClassProviderError},
		{"activate 403", workflowsActivate.ID, "open", only, failing(403), provider.ClassPermission},
		{"deactivate 500", workflowsDeactivate.ID, "open", only, failing(500), provider.ClassProviderError},
		{"deactivate 403", workflowsDeactivate.ID, "open", only, failing(403), provider.ClassPermission},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calls []call
			changes := 0
			env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
				switch {
				case r.Method != http.MethodGet:
					changes++
				case changes > 0:
					return tt.reread()
				}
				return jsonResponse(200, workflowJSONOf(ownWorkflow, "W", ownProject)), nil
			})
			_, err := env.confirmed(tt.tool, tt.connection, tt.arguments)
			if err == nil || classOf(err) != tt.class || strings.Count(err.Error(), uncertain) != 1 {
				t.Fatalf("err = %v, want class %s with the uncertain suffix once", err, tt.class)
			}
			if changes != 1 {
				t.Fatalf("changes = %d, want 1", changes)
			}
		})
	}
}
