package n8n

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func foldered(parent, role string) string {
	body := strings.Replace(workflowJSONOf(ownWorkflow, "Own", ownProject), "workflow:owner", role, 1)
	if parent == "" {
		return body
	}
	return strings.TrimSuffix(body, "}") + `,"parentFolder":` + parent + `}`
}

func TestWorkflowsReadReportsTheFolder(t *testing.T) {
	long := strings.Repeat("n", maxFolderNameLength+50)
	for _, tt := range []struct{ parent, role, connection, want string }{
		{"", "workflow:owner", "open", ""},
		{"null", "workflow:owner", "open", `{"top_level":true}`},
		{`{"id":"F1","name":"In\u0007v"}`, "workflow:owner", "open", `{"id":"F1","name":"In v"}`},
		{`{"id":"a/b","name":"x"}`, "workflow:owner", "open", ""},
		{`"F1"`, "workflow:owner", "open", ""},
		{`{"id":"F1","name":"` + long + `"}`, "workflow:owner", "open", "capped"},
		{`{"id":"F1","name":"x"}`, "workflow:owner", "both", `{"id":"F1","name":"x"}`},
		{`{"id":"F1","name":"x"}`, "workflow:editor", "both", `{"id":"F1"}`},
	} {
		var calls []call
		env := newEnvironment(t, &calls, func(*http.Request) (*http.Response, error) {
			return jsonResponse(200, foldered(tt.parent, tt.role)), nil
		})
		out, err := env.invoke(workflowsGet.ID, tt.connection, fmt.Sprintf(`{"workflow_id":%q}`, ownWorkflow))
		var got struct {
			Folder json.RawMessage `json:"parent_folder"`
		}
		if err != nil || json.Unmarshal([]byte(out), &got) != nil {
			t.Fatalf("%s: %v", tt.parent, err)
		}
		if tt.want == "capped" {
			if len(got.Folder) == 0 || strings.Contains(string(got.Folder), long) {
				t.Errorf("name not capped: %s", got.Folder)
			}
		} else if string(got.Folder) != tt.want {
			t.Errorf("%s on %s: parent_folder = %s, want %s", tt.parent, tt.connection, got.Folder, tt.want)
		}
	}
}

func TestWorkflowsListAsksForTheFolderOnlyOnDemand(t *testing.T) {
	for arguments, want := range map[string]string{
		`{}`: "limit=100", `{"include_folder":false}`: "limit=100",
		`{"include_folder":true}`: "includeParentFolder=true&limit=100",
	} {
		var calls []call
		var query string
		env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
			query = r.URL.RawQuery
			return jsonResponse(200, workflowsPageJSONOf(foldered("null", "workflow:owner"))), nil
		})
		if _, err := env.invoke(workflowsList.ID, "open", arguments); err != nil || query != want {
			t.Errorf("%s: query = %q, want %q, err = %v", arguments, query, want, err)
		}
	}
}

func TestWorkflowsUpdateMovesOnlyWhenAsked(t *testing.T) {
	for name, tt := range map[string]struct {
		argument, after, sent, want string
		unclear                     bool
	}{
		"omitted":      {"", `{"id":"F1"}`, "", "", false},
		"folder":       {`,"parent_folder_id":"F2"`, `{"id":"F2"}`, `"F2"`, `"parent_folder":{"id":"F2"}`, false},
		"top level":    {`,"parent_folder_id":null`, `null`, `null`, `"parent_folder":{"top_level":true}`, false},
		"not reported": {`,"parent_folder_id":"F2"`, "", `"F2"`, `"folder_notice"`, false},
		"other folder": {`,"parent_folder_id":"F2"`, `{"id":"F1"}`, `"F2"`, "", true},
		"not moved":    {`,"parent_folder_id":null`, `{"id":"F1"}`, `null`, "", true},
	} {
		var calls []call
		var put map[string]json.RawMessage
		env := newEnvironment(t, &calls, func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPut {
				raw, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(raw, &put)
				return jsonResponse(200, `{}`), nil
			}
			if put == nil {
				return jsonResponse(200, foldered(`{"id":"F1"}`, "workflow:owner")), nil
			}
			return jsonResponse(200, foldered(tt.after, "workflow:owner")), nil
		})
		out, err := env.confirmed(workflowsUpdate.ID, "open",
			fmt.Sprintf(`{"workflow_id":%q%s,`, ownWorkflow, tt.argument)+minimalCreateArguments("")[1:])
		if string(put["parentFolderId"]) != tt.sent {
			t.Errorf("%s: sent parentFolderId %q, want %q", name, put["parentFolderId"], tt.sent)
		}
		if tt.unclear {
			if err == nil || !strings.Contains(err.Error(), "may have taken effect") {
				t.Errorf("%s: err = %v, want an unclear effect", name, err)
			}
			continue
		}
		if err != nil || !strings.Contains(out, tt.want) ||
			tt.want == "" && strings.Contains(out, "parent_folder") {
			t.Errorf("%s: %s, %v", name, out, err)
		}
	}
}
