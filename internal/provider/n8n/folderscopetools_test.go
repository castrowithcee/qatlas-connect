package n8n

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func TestFolderToolsStayInTheFolderBoundary(t *testing.T) {
	inside, exclusion := []string{"folder/INSIDE"}, []string{"folder/EXCL"}
	for name, tt := range map[string]struct {
		fn                invokeFunc
		targets, excludes []string
		arguments         string
		allowed           bool
	}{
		"get target":             {invokeFoldersGet, inside, nil, `,"folder_id":"INSIDE"`, true},
		"get below":              {invokeFoldersGet, inside, nil, `,"folder_id":"SUB"`, true},
		"get above":              {invokeFoldersGet, inside, nil, `,"folder_id":"OUTER"`, false},
		"get excluded":           {invokeFoldersGet, inside, exclusion, `,"folder_id":"BELOW"`, false},
		"get by exclusion":       {invokeFoldersGet, nil, exclusion, `,"folder_id":"EXCL"`, false},
		"get beside exclusion":   {invokeFoldersGet, nil, exclusion, `,"folder_id":"BESIDE"`, true},
		"create below":           {invokeFoldersCreate, inside, nil, `,"name":"x","parent_folder_id":"INSIDE"`, true},
		"create beside":          {invokeFoldersCreate, inside, nil, `,"name":"x","parent_folder_id":"BESIDE"`, false},
		"create at null":         {invokeFoldersCreate, inside, nil, `,"name":"x","parent_folder_id":null`, false},
		"create without parent":  {invokeFoldersCreate, inside, nil, `,"name":"x"`, false},
		"create in exclusion":    {invokeFoldersCreate, nil, exclusion, `,"name":"x","parent_folder_id":"EXCL"`, false},
		"create at top, exclude": {invokeFoldersCreate, nil, exclusion, `,"name":"x"`, true},
		"rename":                 {invokeFoldersUpdate, inside, nil, `,"folder_id":"SUB","name":"x"`, true},
		"rename above":           {invokeFoldersUpdate, inside, nil, `,"folder_id":"OUTER","name":"x"`, false},
		"move in":                {invokeFoldersUpdate, inside, nil, `,"folder_id":"SUB","parent_folder_id":"INSIDE"`, true},
		"move from outside":      {invokeFoldersUpdate, inside, nil, `,"folder_id":"BESIDE","parent_folder_id":"INSIDE"`, false},
		"move out":               {invokeFoldersUpdate, inside, nil, `,"folder_id":"SUB","parent_folder_id":"BESIDE"`, false},
		"move to the top":        {invokeFoldersUpdate, inside, nil, `,"folder_id":"SUB","parent_folder_id":null`, false},
		"move into exclusion":    {invokeFoldersUpdate, nil, exclusion, `,"folder_id":"SUB","parent_folder_id":"BELOW"`, false},
		"delete, transfer":       {invokeFoldersDelete, inside, nil, `,"folder_id":"SUB","transfer_to_folder_id":"INSIDE"`, true},
		"delete, transfer out":   {invokeFoldersDelete, inside, nil, `,"folder_id":"SUB","transfer_to_folder_id":"BESIDE"`, false},
		"delete, transfer null":  {invokeFoldersDelete, inside, nil, `,"folder_id":"SUB","transfer_to_folder_id":null`, false},
		"delete, no transfer":    {invokeFoldersDelete, inside, nil, `,"folder_id":"SUB"`, false},
		"delete outside":         {invokeFoldersDelete, inside, nil, `,"folder_id":"BESIDE","transfer_to_folder_id":"SUB"`, false},
		"delete above exclusion": {invokeFoldersDelete, nil, exclusion, `,"folder_id":"OUTER"`, false},
		"delete the exclusion":   {invokeFoldersDelete, nil, exclusion, `,"folder_id":"EXCL"`, false},
		"delete beside":          {invokeFoldersDelete, nil, exclusion, `,"folder_id":"SUB"`, true},
		"delete over a workflow": {invokeFoldersDelete, inside, []string{"workflow/W_SUB"},
			`,"folder_id":"SUB","transfer_to_folder_id":"INSIDE"`, false},
		"move over an exclusion": {invokeFoldersUpdate, nil, []string{"folder/BELOW"},
			`,"folder_id":"EXCL","parent_folder_id":"BESIDE"`, true},
		"workflow targets only": {invokeFoldersGet, []string{"workflow/W_SUB"}, nil, `,"folder_id":"SUB"`, false},
	} {
		server := newScopeServer(t)
		_, calls, err := run(t, tt.fn, excludingConnection(tt.targets, tt.excludes...), folderArgs(tt.arguments), server.handle)
		if tt.allowed != (err == nil) || tt.allowed != (len(server.changed) == 1) || !tt.allowed && !isInvalidRequest(err) ||
			requestCount(calls, "/folders") > 2 {
			t.Errorf("%s: %v, sent %v", name, err, server.changed)
		}
		if err != nil && (strings.Contains(err.Error(), "name of") || strings.Contains(err.Error(), "exclu")) {
			t.Errorf("%s: refusal names the boundary: %v", name, err)
		}
	}
}

func TestFoldersListKeepsRowsNamesAndPagesInTheBoundary(t *testing.T) {
	resolved := excludingConnection([]string{"folder/INSIDE"}, "folder/EXCL")
	// n8n sorts BELOW BESIDE EXCL INSIDE OUTER SUB; two rows per page, only INSIDE and SUB are inside.
	skip, got, paths := "0", []string{}, map[string]string{}
	for pages := 0; skip != ""; pages++ {
		result, calls, err := run(t, invokeFoldersList, resolved, folderArgs(`,"limit":2,"skip":`+skip), newScopeServer(t).handle)
		var page struct {
			FoldersPage
			NextSkip json.Number `json:"next_skip"`
		}
		if err != nil || json.Unmarshal([]byte(result), &page) != nil || pages > 3 || len(calls) != 2 {
			t.Fatalf("page at %s: %s, %v, %v", skip, result, err, calls)
		}
		for _, f := range page.Folders {
			got = append(got, f.ID)
			paths[f.ID] = strings.Join(f.Path, ">")
		}
		if page.Count != len(page.Folders) || page.HasMore != (page.NextSkip != "") {
			t.Errorf("page at %s = %+v", skip, page)
		}
		skip = page.NextSkip.String()
	}
	if !slices.Equal(got, []string{"INSIDE", "SUB"}) || paths["INSIDE"] != "name of INSIDE" ||
		paths["SUB"] != "name of INSIDE>name of SUB" {
		t.Errorf("folders = %v, paths = %v", got, paths)
	}
}

func TestFoldersListFiltersStayInTheBoundary(t *testing.T) {
	resolved := excludingConnection([]string{"folder/INSIDE"}, "folder/EXCL")
	for arguments, allowed := range map[string]bool{
		`,"parent_folder_id":"INSIDE"`: true, `,"parent_folder_id":null`: true, `,"exclude_folder_id":"SUB"`: true,
		`,"parent_folder_id":"OUTER"`: false, `,"parent_folder_id":"EXCL"`: false, `,"exclude_folder_id":"OUTER"`: false,
		`,"exclude_folder_id":"BELOW"`: false,
	} {
		_, calls, err := run(t, invokeFoldersList, resolved, folderArgs(arguments), newScopeServer(t).handle)
		if allowed != (err == nil) || !allowed && (!isInvalidRequest(err) || len(calls) != 1) {
			t.Errorf("%s: %v, %v", arguments, err, calls)
		}
	}
	server := newScopeServer(t)
	server.list = func() (*http.Response, error) { return jsonResponse(403, `{}`), nil }
	if result, _, err := run(t, invokeFoldersList, resolved, folderArgs(""), server.handle); err != nil ||
		!strings.Contains(result, `"folders":[]`) {
		t.Errorf("unreadable folder tree: %s, %v", result, err)
	}
}

func TestVisiblePathFitsTheChainOrIsLeftOut(t *testing.T) {
	chain := []string{"SUB", "INSIDE", "OUTER"}
	for _, tt := range []struct {
		folders    []string
		path, want string
	}{
		{nil, "o>i>s", "o>i>s"},
		{[]string{"INSIDE"}, "o>i>s", "i>s"},
		{[]string{"INSIDE"}, "o>i", "i"},
		{[]string{"SUB", "OUTER"}, "o>i>s", "o>i>s"},
		{[]string{"SUB"}, "o>i", ""},
		{[]string{"INSIDE"}, "x>o>i>s", ""},
		{[]string{"INSIDE"}, "s", ""},
	} {
		got := strings.Join(scope{folders: tt.folders}.visiblePath(strings.Split(tt.path, ">"), chain), ">")
		if got != tt.want {
			t.Errorf("%v %s = %q, want %q", tt.folders, tt.path, got, tt.want)
		}
	}
}

func TestProjectDeleteRefusesAnExcludedFolder(t *testing.T) {
	project := []string{"project/" + ownProject}
	for name, tt := range map[string]struct {
		targets, excludes []string
		status            int
		deleted           bool
	}{
		"folder of the project":  {project, []string{"folder/BELOW"}, 0, false},
		"folder elsewhere":       {project, []string{"folder/ELSEWHERE"}, 0, true},
		"folders unreadable":     {project, []string{"folder/ELSEWHERE"}, 403, false},
		"server error":           {project, []string{"folder/ELSEWHERE"}, 500, false},
		"with a folder target":   {append([]string{"folder/INSIDE"}, project...), nil, 0, false},
		"with a folder below it": {append([]string{"folder/INSIDE"}, project...), []string{"folder/EXCL"}, 0, false},
	} {
		server := newScopeServer(t)
		if tt.status != 0 {
			server.list = func() (*http.Response, error) { return jsonResponse(tt.status, `{}`), nil }
		}
		_, _, err := run(t, invokeProjectsDelete, excludingConnection(tt.targets, tt.excludes...), folderArgs(""), server.handle)
		if tt.deleted != (err == nil) || tt.deleted != (len(server.changed) == 1) {
			t.Errorf("%s: %v, sent %v", name, err, server.changed)
		}
	}
}

func TestFolderTargetsCloseWhatWorkflowTargetsClose(t *testing.T) {
	folder := resolvedConnection("folder/INSIDE", "project/"+ownProject)
	for name, fn := range map[string]invokeFunc{"credentials": invokeCredentialsList, "variables": invokeVariablesList,
		"tables": invokeDataTablesList, "tags": invokeTagsList, "users": invokeUsersList,
		"audit": invokeAuditGenerate, "source control": invokeSourceControlStatus} {
		if _, _, err := run(t, fn, folder, `{}`, nil); !isInvalidRequest(err) {
			t.Errorf("%s = %v", name, err)
		}
	}
	for name, fn := range map[string]invokeFunc{"create": invokeProjectsCreate, "update": invokeProjectsUpdate,
		"members": invokeMembersList} {
		if _, _, err := run(t, fn, folder, folderArgs(`,"name":"x"`), nil); !isInvalidRequest(err) {
			t.Errorf("project %s = %v", name, err)
		}
	}
}

// Through the core the tools stay offered and their answers keep to the declared schemas.
func TestFolderTargetRunsThroughTheCore(t *testing.T) {
	cfg := coreConfig()
	cfg.Connections["folder"] = config.Connection{Service: "n8n", Credential: "n8n-reader", Effects: allEffects,
		Targets: []string{"folder/INSIDE"}, Exclude: []string{"folder/EXCL"}}
	var calls []call
	serve(t, &calls, newScopeServer(t).handle)
	reads := 0
	env := &environment{core: application.New(registry(t), cfg, resolver(nil, &reads), nil)}
	result, err := env.invoke(foldersList.ID, "folder", folderArgs(`,"limit":4`))
	if err != nil || !strings.Contains(result, `"next_skip":4`) || !strings.Contains(result, `"INSIDE"`) {
		t.Fatalf("folders.list = %s, %v", result, err)
	}
	if _, err := env.confirmed(workflowsCreate.ID, "folder", `{"parent_folder_id":"SUB"`+updateBody); err != nil {
		t.Fatalf("workflows.create = %v", err)
	}
	reads = 0
	if _, err := env.confirmed(workflowsCreate.ID, "folder", `{"parent_folder_id":null`+updateBody); err == nil || reads != 0 {
		t.Fatalf("workflows.create at the top level = %v, %d secret reads", err, reads)
	}
}
