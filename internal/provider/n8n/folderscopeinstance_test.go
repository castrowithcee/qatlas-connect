package n8n

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

const excludedFolder = "folder/EXCL"

func isDelete(c call) bool { return c.method == http.MethodDelete }

func TestAuditHonoursFolderExclusions(t *testing.T) {
	s := newScopeServer(t)
	node := func(id string) string {
		return fmt.Sprintf(`{"kind":"node","workflowId":%q,"workflowName":"n","nodeType":"t"}`, id)
	}
	body := `{"Nodes Risk Report":{"risk":"nodes","sections":[{"title":"T","location":[` +
		node("W_INSIDE") + `,` + node("W_TOP") + `,` + node("W_EXCL") + `,` + node("W_BELOW") + `,` +
		node("W_NOPE") + `]}]}}`
	out, _, err := run(t, invokeAuditGenerate, excludingConnection(nil, excludedFolder), `{}`,
		func(r *http.Request) (*http.Response, error) {
			path := strings.TrimPrefix(r.URL.Path, apiPath)
			if r.Method == http.MethodPost && path == "/audit" {
				return jsonResponse(200, body), nil
			}
			if id, ok := strings.CutPrefix(path, "/workflows/"); ok {
				return jsonResponse(200, s.workflow(id)), nil
			}
			return s.handle(r)
		})
	if err != nil {
		t.Fatal(err)
	}
	var result AuditResult
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, l := range result.Reports[0].Sections[0].Locations {
		kept = append(kept, l.WorkflowID)
	}
	if strings.Join(kept, ",") != "W_INSIDE,W_TOP" {
		t.Fatalf("kept = %v", kept)
	}
}

// statusFile is one workflow, project, or folder file; folder is the raw parentFolderId, "" to leave it out.
func statusFile(typ, id, folder string) string {
	parent := ""
	if folder != "" {
		parent = `,"parentFolderId":` + folder
	}
	return fmt.Sprintf(`{"id":%q,"type":%q,"status":"modified","owner":{"projectId":%q},`+
		`"folderPath":["name of EXCL"],"remoteFolderPath":["name of EXCL"]%s}`, id, typ, ownProject, parent)
}

// folderStatusServer answers a status with files and everything the folder check reads.
func folderStatusServer(t *testing.T, s *scopeServer, files ...string) func(*http.Request) (*http.Response, error) {
	control := sourceControlServer(t, files, files)
	return func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, apiPath)
		if strings.HasPrefix(path, "/source-control/") {
			return control(r)
		}
		if id, ok := strings.CutPrefix(path, "/workflows/"); ok {
			if _, known := s.place[id]; !known {
				return jsonResponse(404, `{}`), nil
			}
			return jsonResponse(200, s.workflow(id)), nil
		}
		return s.handle(r)
	}
}

// folderStatusCases are the files a folder exclusion lets through and, by what is wrong with them, refuses.
func folderStatusCases() (allowed []string, refused map[string]string) {
	allowed = []string{statusFile("workflow", "W_INSIDE", `"INSIDE"`), statusFile("workflow", "W_TOP", "null"),
		statusFile("workflow", "W_REMOTE_ONLY", `"SUB"`), statusFile("tags", "tags", "")}
	return allowed, map[string]string{
		"in excluded folder":   statusFile("workflow", "W_EXCL", `"EXCL"`),
		"moved in remotely":    statusFile("workflow", "W_SUB", `"BELOW"`),
		"moved out remotely":   statusFile("workflow", "W_BELOW", `"INSIDE"`),
		"folder not reported":  statusFile("workflow", "W_INSIDE", ""),
		"folder unknown":       statusFile("workflow", "W_NEW_REMOTE", `"ELSEWHERE"`),
		"project holding it":   statusFile("project", ownProject, ""),
		"unreadable project":   statusFile("project", "OTHER_PROJECT", ""),
		"folder file":          statusFile("folders", "SUB", ""),
		"local, unplaced side": statusFile("workflow", "W_BARE", "null"),
	}
}

// folderStatusHandler is folderStatusServer on an instance with a workflow that reports no folder and a project
// whose folders cannot be read.
func folderStatusHandler(t *testing.T, files ...string) func(*http.Request) (*http.Response, error) {
	s := newScopeServer(t)
	s.place["W_BARE"] = ""
	next := folderStatusServer(t, s, files...)
	return func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/projects/OTHER_PROJECT/") {
			return jsonResponse(403, `{}`), nil
		}
		return next(r)
	}
}

func TestSourceControlStatusHonoursFolderExclusions(t *testing.T) {
	allowed, refused := folderStatusCases()
	files := append([]string{}, allowed...)
	for _, f := range refused {
		files = append(files, f)
	}
	out, _, err := run(t, invokeSourceControlStatus, excludingConnection(nil, excludedFolder),
		`{"direction":"pull"}`, folderStatusHandler(t, files...))
	var status SourceControlStatus
	if err != nil || json.Unmarshal([]byte(out), &status) != nil || status.Count != len(allowed) ||
		strings.Contains(out, "name of EXCL") {
		t.Fatalf("out = %s, err = %v", out, err)
	}
}

func TestSourceControlChangesHonourFolderExclusions(t *testing.T) {
	resolved := excludingConnection(nil, excludedFolder)
	allowed, refused := folderStatusCases()
	_, calls, err := run(t, invokeSourceControlPull, resolved, `{}`, folderStatusHandler(t, allowed...))
	if err != nil || calls[len(calls)-1].method != http.MethodPost {
		t.Fatalf("pull: err = %v, calls = %+v", err, calls)
	}
	push := `{"commit_message":"m","files":[{"type":"workflow","id":"W_INSIDE"}]}`
	_, calls, err = run(t, invokeSourceControlPush, resolved, push, folderStatusHandler(t, allowed...))
	if err != nil || calls[len(calls)-1].method != http.MethodPost {
		t.Fatalf("push: err = %v, calls = %+v", err, calls)
	}
	for name, file := range refused {
		refusesSourceChange(t, name, file)
	}
}

// refusesSourceChange expects a pull whose preview holds file, and a push that names it, to be refused.
func refusesSourceChange(t *testing.T, name, file string) {
	t.Helper()
	var entry struct{ ID, Type string }
	if err := json.Unmarshal([]byte(file), &entry); err != nil {
		t.Fatal(err)
	}
	named := fmt.Sprintf(`{"commit_message":"m","files":[{"type":%q,"id":%q}]}`, entry.Type, entry.ID)
	for invoke, args := range map[*invokeFunc]string{&pullSource: `{}`, &pushSource: named} {
		_, calls, err := run(t, *invoke, excludingConnection(nil, excludedFolder), args, folderStatusHandler(t, file))
		if !isInvalidRequest(err) || strings.Contains(err.Error(), "EXCL") ||
			slices.ContainsFunc(calls, func(c call) bool { return c.method != http.MethodGet }) {
			t.Fatalf("%s: err = %v, calls = %+v", name, err, calls)
		}
	}
}

var pullSource, pushSource invokeFunc = invokeSourceControlPull, invokeSourceControlPush

func TestUsersDeleteHonoursFolderExclusions(t *testing.T) {
	const freeProject = "PROJECT_FREE_0009"
	deleteAll := fmt.Sprintf(`{"user_id":%q,"delete_owned_resources":true}`, someUser)
	server := func(projects int, members map[string]string) func(*http.Request) (*http.Response, error) {
		s := newScopeServer(t)
		return func(r *http.Request) (*http.Response, error) {
			path := strings.TrimPrefix(r.URL.Path, apiPath)
			switch {
			case path == "/projects":
				return jsonResponse(projects, `{"data":[{"id":"`+ownProject+`"},{"id":"`+freeProject+`"}]}`), nil
			case path == "/projects/"+freeProject+"/folders":
				return jsonResponse(200, `{"count":0,"data":[]}`), nil
			case strings.HasSuffix(path, "/users"):
				id := strings.TrimSuffix(strings.TrimPrefix(path, "/projects/"), "/users")
				return jsonResponse(200, membersBody(members[id])), nil
			case r.Method == http.MethodDelete:
				return jsonResponse(200, `{}`), nil
			}
			return s.handle(r)
		}
	}
	for name, tt := range map[string]struct {
		resolved *config.Resolved
		status   int
		members  map[string]string
		refused  bool
	}{
		"member of the holding project": {excludingConnection(nil, excludedFolder), 200,
			map[string]string{ownProject: someUser}, true},
		"member of another project": {excludingConnection(nil, excludedFolder), 200,
			map[string]string{freeProject: someUser}, false},
		"projects not listable": {excludingConnection(nil, excludedFolder), 403, nil, true},
		"excluded folder absent": {excludingConnection(nil, "folder/GONE"), 200,
			map[string]string{ownProject: someUser}, false},
	} {
		_, calls, err := run(t, invokeUsersDelete, tt.resolved, deleteAll, server(tt.status, tt.members))
		deleted := len(calls) > 0 && isDelete(calls[len(calls)-1])
		if tt.refused != isInvalidRequest(err) || deleted == tt.refused {
			t.Fatalf("%s: err = %v, calls = %+v", name, err, calls)
		}
	}
}

// folderBrowseServer holds one folder in the personal project and, in project p1, top with a and b below it.
func folderBrowseServer() func(*http.Request) (*http.Response, error) {
	row := func(id, parent string, subs int) string {
		return strings.TrimSuffix(folderBodyNamed(id, parent), "}") + fmt.Sprintf(`,"subFolderCount":%d}`, subs)
	}
	return func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, apiPath)
		filter := r.URL.Query().Get("filter")
		switch {
		case path == "/projects":
			return jsonResponse(200, `{"data":[{"id":"p1"}]}`), nil
		case path == "/projects/personal/folders" && filter == `{"parentFolderId":"0"}`:
			return jsonResponse(200, `{"count":1,"data":[`+row("mine", "", 0)+`]}`), nil
		case path == "/projects/personal/folders":
			return jsonResponse(200, `{"count":0,"data":[]}`), nil
		case path == "/projects/p1/folders" && filter == `{"parentFolderId":"0"}`:
			return jsonResponse(200, `{"count":2,"data":[`+row("top", "", 1)+`,`+row("deep", "top", 0)+`]}`), nil
		case path == "/projects/p1/folders" && filter == `{"parentFolderId":"top"}`:
			if r.URL.Query().Get("skip") == "1" {
				return jsonResponse(200, `{"count":2,"data":[`+row("b", "top", 0)+`]}`), nil
			}
			return jsonResponse(200, `{"count":2,"data":[`+row("a", "top", 0)+`]}`), nil
		}
		return jsonResponse(403, `{}`), nil
	}
}

func TestBrowseFoldersNestsThemUnderProjectAndFolder(t *testing.T) {
	handler := folderBrowseServer()
	list := func(parent, cursor string) config.TargetPage {
		page, _, err := browse(t, handler, config.TargetListRequest{Kind: "folder", Parent: parent, Cursor: cursor})
		if err != nil {
			t.Fatalf("%q: %v", parent, err)
		}
		return page
	}
	if page := list("", ""); len(page.Entries) != 1 || page.Entries[0].Target != "folder/mine" ||
		page.Entries[0].HasChildren {
		t.Fatalf("top = %+v", page)
	}
	if page := list("project/p1", ""); len(page.Entries) != 1 || page.Entries[0].Target != "folder/top" ||
		!page.Entries[0].HasChildren {
		t.Fatalf("project = %+v", page)
	}
	first := list("folder/top", "")
	if len(first.Entries) != 1 || first.Entries[0].Target != "folder/a" || first.Next != "p1 1" {
		t.Fatalf("folder = %+v", first)
	}
	if page := list("folder/top", first.Next); len(page.Entries) != 1 || page.Entries[0].Target != "folder/b" ||
		page.Next != "" {
		t.Fatalf("second page = %+v", page)
	}
	if _, _, err := browse(t, handler, config.TargetListRequest{Kind: "folder", Parent: "project/p2"}); err == nil {
		t.Fatal("a project without folder access listed folders")
	}
}
