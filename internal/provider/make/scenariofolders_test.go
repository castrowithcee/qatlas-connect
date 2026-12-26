package makeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// namedFolderTree is folderTreeJSON with names and paths as Make reports them, counts included.
const namedFolderTree = `{"scenariosFolders":[{"id":290,"name":"Outer","path":"Outer","children":[` +
	`{"id":300,"name":"O","path":"Outer/O","scenariosSubtreeTotal":3,"children":[` +
	`{"id":310,"name":"C","path":"Outer/O/C","children":[{"id":311,"name":"G","path":"Outer/O/C/G","children":[]}]}]},` +
	`{"id":320,"name":"Sib","path":"Outer/Sib","children":[]}]},{"id":400,"name":"F","path":"F","children":[]}]}`

// folderFake answers the folder tree and scenario reads and records each changing request with its body.
type folderFake struct {
	calls   []call
	changes []string
	// scenarioFolder is the folder every scenario read reports.
	scenarioFolder int64
	// status answers a changing request with this failure instead of success.
	status int
}

func (f *folderFake) serve(t *testing.T) {
	t.Helper()
	serve(t, &f.calls, func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, apiPath)
		switch {
		case r.Method != http.MethodGet:
			var body []byte
			if r.Body != nil {
				body, _ = io.ReadAll(r.Body)
			}
			f.changes = append(f.changes, strings.TrimSpace(r.Method+" "+path+" "+string(body)))
			if f.status != 0 {
				return jsonResponse(f.status, `{"message":"`+foreignCanary+`"}`), nil
			}
			id := "500"
			if path != "/scenarios-folders" {
				id = strings.TrimPrefix(path, "/scenarios-folders/")
			}
			if r.Method == http.MethodDelete {
				return jsonResponse(200, `{"scenarioFolder":`+id+`}`), nil
			}
			return jsonResponse(200, `{"scenarioFolder":{"id":`+id+`,"name":"New","path":"Outer/New"}}`), nil
		case path == "/scenarios-folders":
			return jsonResponse(200, namedFolderTree), nil
		}
		return jsonResponse(200, `{"scenario":`+
			scenarioInFolder(ownScenario, ownTeam, f.scenarioFolder)+`}`), nil
	})
}

// run calls the handler of one folder tool on a connection with these targets and exclusions.
func (f *folderFake) run(t *testing.T, op, args string, targets []string, excludes ...string) (string, error) {
	t.Helper()
	_, handler, ok := registry(t).Lookup(op)
	if !ok {
		t.Fatalf("no handler for %s", op)
	}
	red := &redact.Redactor{}
	resolved := excluding(resolvedConnection(append([]string{"team/" + itoa64(ownTeam)}, targets...)...), excludes...)
	result, err := handler(context.Background(), resolved, resolver(red, nil), red, json.RawMessage(args))
	if err != nil {
		return "", err
	}
	encoded, _ := json.Marshal(result)
	return string(encoded), nil
}

var ownFolderTarget = []string{"folder/" + itoa64(ownFolder)}

func TestScenarioFolderToolsSendTheDocumentedRequests(t *testing.T) {
	for _, c := range []struct{ op, args, want string }{
		{scenarioFoldersList.ID, `{}`, ""},
		{scenarioFoldersCreate.ID, `{"name":"New"}`, `POST /scenarios-folders {"name":"New","teamId":1001}`},
		{scenarioFoldersCreate.ID, `{"name":"New","parent_id":300}`,
			`POST /scenarios-folders {"name":"New","parentId":300,"teamId":1001}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"name":"New"}`, `PATCH /scenarios-folders/310 {"name":"New"}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"parent_id":320,"name":"New"}`,
			`PATCH /scenarios-folders/310 {"name":"New","parentId":320}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"clear_parent":true}`,
			`PATCH /scenarios-folders/310 {"parentId":null}`},
		{scenarioFoldersDelete.ID, `{"folder_id":310}`, `DELETE /scenarios-folders/310`},
	} {
		f := &folderFake{}
		f.serve(t)
		if _, err := f.run(t, c.op, c.args, nil); err != nil {
			t.Fatalf("%s %s: %v", c.op, c.args, err)
		}
		read := f.calls[0]
		if read.method != http.MethodGet || read.path != apiPath+"/scenarios-folders" ||
			read.query.Get("teamId") != itoa64(ownTeam) || read.query.Get("childrenDepth") != "all" {
			t.Fatalf("%s read = %+v", c.op, read)
		}
		if got := strings.Join(f.changes, ";"); got != c.want || len(f.calls) != 1+len(f.changes) {
			t.Fatalf("%s sent %q in %d requests, want %q", c.op, got, len(f.calls), c.want)
		}
	}
}

func TestScenarioFolderTargetBoundsCreateAndMove(t *testing.T) {
	f := &folderFake{}
	f.serve(t)
	for _, c := range []struct{ op, args string }{
		{scenarioFoldersCreate.ID, `{"name":"New","parent_id":311}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":311,"parent_id":300}`},
	} {
		if _, err := f.run(t, c.op, c.args, ownFolderTarget); err != nil {
			t.Fatalf("%s %s: %v", c.op, c.args, err)
		}
	}
	if len(f.changes) != 2 {
		t.Fatalf("changes = %v", f.changes)
	}
	f.changes = nil
	refused := errFolderRefused().Error()
	for _, c := range []struct{ op, args string }{
		{scenarioFoldersCreate.ID, `{"name":"New"}`},
		{scenarioFoldersCreate.ID, `{"name":"New","parent_id":290}`},
		{scenarioFoldersCreate.ID, `{"name":"New","parent_id":999}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"parent_id":320}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"clear_parent":true}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":320,"name":"x"}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":999,"name":"x"}`},
		{scenarioFoldersDelete.ID, `{"folder_id":290}`},
		{scenarioFoldersDelete.ID, `{"folder_id":999}`},
	} {
		if _, err := f.run(t, c.op, c.args, ownFolderTarget); !isInvalidRequest(err) || err.Error() != refused {
			t.Fatalf("%s %s: err = %v", c.op, c.args, err)
		}
	}
	for _, args := range []string{`{"folder_id":300,"parent_id":300}`, `{"folder_id":300,"parent_id":311}`} {
		if _, err := f.run(t, scenarioFoldersUpdate.ID, args, ownFolderTarget); !isInvalidRequest(err) {
			t.Fatalf("%s: err = %v", args, err)
		}
	}
	if len(f.changes) != 0 {
		t.Fatalf("changes = %v", f.changes)
	}
}

func TestScenarioFolderListStaysInsideTheTargets(t *testing.T) {
	f := &folderFake{}
	f.serve(t)
	got, err := f.run(t, scenarioFoldersList.ID, `{}`, ownFolderTarget)
	if err != nil || !strings.Contains(got, `"count":3`) || strings.Contains(got, "Outer") ||
		strings.Contains(got, "290") || !strings.Contains(got, `"path":"O/C/G"`) {
		t.Fatalf("list = %s, %v", got, err)
	}
	got, err = f.run(t, scenarioFoldersList.ID, `{"parent_id":310}`, nil)
	if err != nil || !strings.Contains(got, `"count":1`) || !strings.Contains(got, `"path":"Outer/O/C/G"`) {
		t.Fatalf("list below = %s, %v", got, err)
	}
}

func TestExcludedScenarioFoldersAreHiddenAndRefused(t *testing.T) {
	f := &folderFake{scenarioFolder: grandchildFolder}
	f.serve(t)
	got, err := f.run(t, scenarioFoldersList.ID, `{}`, nil, "folder/310")
	if err != nil || strings.Contains(got, `"id":310`) || strings.Contains(got, `"id":311`) ||
		strings.Contains(got, "scenarios_subtree_total") || !strings.Contains(got, `"count":4`) {
		t.Fatalf("list = %s, %v", got, err)
	}
	for _, c := range []struct{ op, args, exclude string }{
		{scenarioFoldersList.ID, `{"parent_id":310}`, "folder/310"},
		{scenarioFoldersCreate.ID, `{"name":"New","parent_id":311}`, "folder/310"},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"name":"x"}`, "folder/310"},
		{scenarioFoldersUpdate.ID, `{"folder_id":320,"parent_id":310}`, "folder/310"},
		{scenarioFoldersDelete.ID, `{"folder_id":311}`, "folder/310"},
		{scenarioFoldersDelete.ID, `{"folder_id":300}`, "folder/310"},
		{scenarioFoldersDelete.ID, `{"folder_id":310}`, "scenario/10"},
		{scenarioFoldersUpdate.ID, `{"folder_id":300,"parent_id":400}`, "folder/311"},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"clear_parent":true}`, "scenario/10"},
	} {
		_, err := f.run(t, c.op, c.args, nil, c.exclude)
		if !isInvalidRequest(err) || err.Error() != errFolderRefused().Error() {
			t.Fatalf("%s %s without %s: err = %v", c.op, c.args, c.exclude, err)
		}
	}
	if len(f.changes) != 0 {
		t.Fatalf("changes = %v", f.changes)
	}
}

// The targeted folder and any folder holding one cannot be deleted, also beside scenario targets.
func TestTargetedScenarioFoldersAreNotDeleted(t *testing.T) {
	f := &folderFake{}
	f.serve(t)
	for _, c := range []struct {
		args    string
		targets []string
	}{
		{`{"folder_id":300}`, ownFolderTarget},
		{`{"folder_id":310}`, []string{"folder/300", "folder/311", "scenario/10"}},
	} {
		if _, err := f.run(t, scenarioFoldersDelete.ID, c.args, c.targets); !isInvalidRequest(err) {
			t.Fatalf("%s %v: err = %v", c.args, c.targets, err)
		}
	}
	if len(f.changes) != 0 {
		t.Fatalf("changes = %v", f.changes)
	}
}

func TestScenarioFolderToolsNeedReachAndAToolsListForDelete(t *testing.T) {
	cfg := coreConfig()
	cfg.Connections["folderdelete"] = config.Connection{Service: "make", Credential: "make-reader",
		Effects: allEffects, Tools: []string{scenarioFoldersDelete.ID}, Target: "team/" + itoa64(ownTeam)}
	core := application.New(registry(t), cfg, resolver(nil, nil), nil)
	for connection, want := range map[string]bool{"open": false, "folderdelete": true} {
		_, err := core.Describe(application.DescribeRequest{Operation: scenarioFoldersDelete.ID, Connection: connection})
		if (err == nil) != want {
			t.Errorf("delete on %s: offered = %v, want %v (%v)", connection, err == nil, want, err)
		}
	}
	metadata, _ := registry(t).ProviderMetadata(Provider)
	for _, profile := range metadata.Profiles {
		if slices.Contains(profile.Tools, scenarioFoldersDelete.ID) {
			t.Errorf("profile %s holds delete", profile.ID)
		}
	}
	f := &folderFake{}
	f.serve(t)
	for _, targets := range [][]string{{"organization/501"}, {"team/1001", "scenario/10"}} {
		for _, tool := range []string{"list", "create", "update", "delete"} {
			op := scenarioFolderPrefix + tool
			if ok, _ := reaches(op, targets); ok {
				t.Errorf("reaches(%s, %v) = true", op, targets)
			}
			_, handler, _ := registry(t).Lookup(op)
			red := &redact.Redactor{}
			_, err := handler(context.Background(), resolvedConnection(targets...), resolver(red, nil), red,
				json.RawMessage(`{"folder_id":300,"name":"x"}`))
			if !isInvalidRequest(err) {
				t.Errorf("%s on %v: err = %v", op, targets, err)
			}
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %+v", f.calls)
	}
	if ok, _ := reaches(scenarioFoldersList.ID, []string{"team/1001", "folder/300", "scenario/10"}); !ok {
		t.Error("a folder target must reach the folder tools")
	}
}

func TestScenarioFolderChangesReportAnUnclearOutcome(t *testing.T) {
	for _, c := range []struct{ op, args string }{
		{scenarioFoldersCreate.ID, `{"name":"New"}`},
		{scenarioFoldersUpdate.ID, `{"folder_id":310,"name":"New"}`},
		{scenarioFoldersDelete.ID, `{"folder_id":310}`},
	} {
		f := &folderFake{status: http.StatusInternalServerError}
		f.serve(t)
		_, err := f.run(t, c.op, c.args, nil)
		if err == nil || !strings.Contains(err.Error(), "may have taken effect") ||
			strings.Contains(err.Error(), foreignCanary) || len(f.changes) != 1 {
			t.Fatalf("%s: err = %v, changes = %s", c.op, err, fmt.Sprint(f.changes))
		}
	}
}
