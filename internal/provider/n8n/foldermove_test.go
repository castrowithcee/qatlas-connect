package n8n

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestWorkflowsMoveNeedsAReachableOwningProject(t *testing.T) {
	target, exclusion := []string{"project/" + ownProject}, "project/"+foreignProject
	share := func(role, project string) string { return fmt.Sprintf(`{"role":%q,"projectId":%q}`, role, project) }
	owned := share("workflow:owner", ownProject)
	sharedIn := share("workflow:owner", foreignProject) + "," + share("workflow:editor", ownProject)
	for name, tt := range map[string]struct {
		targets, excludes []string
		shares            string
		moves             bool
	}{
		"owned, target":              {target, nil, owned, true},
		"owned, exclusion":           {nil, []string{exclusion}, owned, true},
		"shared in, target":          {target, nil, sharedIn, false},
		"shared in, exclusion":       {nil, []string{exclusion}, sharedIn, false},
		"owner unknown, target":      {target, nil, share("workflow:editor", ownProject), false},
		"shared in, no project rule": {nil, nil, sharedIn, true},
	} {
		for folder, moves := range map[string]bool{`"F1"`: tt.moves, `null`: tt.moves, "": true} {
			parent, argument := "null", ""
			if folder != "" {
				argument = `,"parent_folder_id":` + folder
			}
			if folder == `"F1"` {
				parent = `{"id":"F1","name":"F"}`
			}
			body := fmt.Sprintf(`{"id":"W","name":"W","nodes":[],"connections":{},"shared":[%s],"parentFolder":%s}`,
				tt.shares, parent)
			sent := ""
			_, calls, err := run(t, invokeWorkflowsUpdate, excludingConnection(tt.targets, tt.excludes...),
				`{"workflow_id":"W"`+argument+updateBody, func(r *http.Request) (*http.Response, error) {
					if r.Method == http.MethodPut {
						raw, _ := io.ReadAll(r.Body)
						sent = string(raw)
					}
					return jsonResponse(200, body), nil
				})
			if moves {
				asked := strings.Contains(sent, `"parentFolderId":`+folder)
				if err != nil || len(calls) != 3 || asked != (folder != "") {
					t.Errorf("%s, folder %q: err = %v, sent %s", name, folder, err, sent)
				}
				continue
			}
			if !isInvalidRequest(err) || len(calls) != 1 || sent != "" ||
				strings.Contains(err.Error(), foreignProject) || strings.Contains(err.Error(), "F1") {
				t.Errorf("%s, folder %q: err = %v, calls = %+v", name, folder, err, calls)
			}
		}
	}
}
