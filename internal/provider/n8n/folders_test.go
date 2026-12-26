package n8n

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

const (
	ownFolder   = "FOLDER_0001"
	childFolder = "FOLDER_0002"
	otherFolder = "FOLDER_0003"
)

func folderBody(id, parent string) string {
	ref, parentID := "null", "null"
	if parent != "" {
		ref, parentID = fmt.Sprintf(`{"id":%q,"name":"P","parentFolderId":null}`, parent), fmt.Sprintf("%q", parent)
	}
	return fmt.Sprintf(`{"id":%q,"name":"Inv\u0007","parentFolderId":%s,"parentFolder":%s,`+
		`"createdAt":"c","updatedAt":"u","tags":[{"id":"t1","name":"prod"}],"path":["A","B"],`+
		`"workflowCount":2,"subFolderCount":0}`, id, parentID, ref)
}

func folderServer(t *testing.T, sent *[]string) func(*http.Request) (*http.Response, error) {
	base := apiPath + "/projects/" + ownProject + "/folders"
	return func(r *http.Request) (*http.Response, error) {
		raw := ""
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			raw = string(b)
		}
		*sent = append(*sent, r.Method+" "+strings.TrimPrefix(r.URL.RequestURI(), base)+" "+raw)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			return jsonResponse(200, `{"count":1,"data":[`+folderBody(ownFolder, "")+`]}`), nil
		case r.Method == http.MethodDelete:
			return jsonResponse(204, ""), nil
		case r.Method == http.MethodPost:
			return jsonResponse(201, folderBody(childFolder, ownFolder)), nil
		case r.Method == http.MethodPatch && strings.Contains(raw, "parentFolderId"):
			return jsonResponse(200, folderBody(ownFolder, "")), nil
		case r.URL.Path == base+"/"+ownFolder:
			return jsonResponse(200, folderBody(ownFolder, "")), nil
		}
		t.Errorf("unexpected request to %s %s", r.Method, r.URL.Path)
		return jsonResponse(500, `{}`), nil
	}
}

func folderArgs(rest string) string { return fmt.Sprintf(`{"project_id":%q%s}`, ownProject, rest) }

func TestFolderToolsSendTheDocumentedRequests(t *testing.T) {
	var calls []call
	var sent []string
	env := newEnvironment(t, &calls, folderServer(t, &sent))
	result, err := env.invoke(foldersList.ID, "pdelete", folderArgs(`,"parent_folder_id":null,"name":"In",`+
		`"tags":["prod"],"exclude_folder_id":"X1","sort":"name:desc","skip":2,"limit":5`))
	query := calls[0].query
	if err != nil || query.Get("skip") != "2" || query.Get("take") != "5" || query.Get("sortBy") != "name:desc" ||
		query.Get("select") != folderListSelect || query.Get("filter") !=
		`{"excludeFolderIdAndDescendants":"X1","name":"In","parentFolderId":"0","tags":["prod"]}` ||
		!strings.Contains(result, `"path":["A","B"]`) || !strings.Contains(result, `"name":"Inv "`) {
		t.Fatalf("list: %s, %v, %v", result, err, query)
	}
	sent = nil
	if _, err := env.invoke(foldersGet.ID, "pdelete", folderArgs(`,"folder_id":"`+ownFolder+`"`)); err != nil {
		t.Fatalf("get: %v", err)
	}
	for _, s := range []struct{ operation, rest string }{
		{foldersCreate.ID, `,"name":"New","parent_folder_id":"` + ownFolder + `"`},
		{foldersUpdate.ID, `,"folder_id":"` + ownFolder + `","parent_folder_id":null`},
		{foldersDelete.ID, `,"folder_id":"` + ownFolder + `"`},
		{foldersDelete.ID, `,"folder_id":"` + ownFolder + `","transfer_to_folder_id":"` + otherFolder + `"`},
	} {
		if _, err := env.confirmed(s.operation, "pdelete", folderArgs(s.rest)); err != nil {
			t.Fatalf("%s: %v", s.operation, err)
		}
	}
	want := []string{
		"GET /" + ownFolder + " ",
		`POST  {"name":"New","parentFolderId":"` + ownFolder + `"}`,
		`PATCH /` + ownFolder + ` {"parentFolderId":"0"}`,
		"DELETE /" + ownFolder + " ",
		"DELETE /" + ownFolder + "?transferToFolderId=" + otherFolder + " ",
	}
	if strings.Join(sent, "|") != strings.Join(want, "|") {
		t.Fatalf("sent = %q, want %q", sent, want)
	}
}

func TestFolderToolsAreRefusedBeforeAnyRequest(t *testing.T) {
	personal := `{"project_id":"personal","folder_id":"F1","name":"x"}`
	foreign := fmt.Sprintf(`{"project_id":%q,"folder_id":"F1","name":"x"}`, foreignProject)
	own := folderArgs(`,"folder_id":"F1","name":"x"`)
	for _, tool := range []string{foldersList.ID, foldersGet.ID, foldersCreate.ID, foldersUpdate.ID, foldersDelete.ID} {
		arguments := func(a string) string {
			if tool == foldersList.ID {
				a = strings.Replace(a, `,"folder_id":"F1"`, "", 1)
			}
			if tool == foldersGet.ID || tool == foldersDelete.ID {
				a = strings.Replace(a, `,"name":"x"`, "", 1)
			}
			if tool == foldersCreate.ID {
				a = strings.Replace(a, `,"folder_id":"F1"`, "", 1)
			}
			return a
		}
		for _, tt := range []struct{ connection, arguments string }{
			{"pdelete", foreign}, {"pdelete", personal}, {"pdelete-workflow", own}, {"both", own},
		} {
			var calls []call
			env := newEnvironment(t, &calls, noRequest(t))
			_, err := env.confirmed(tool, tt.connection, arguments(tt.arguments))
			if err == nil || len(calls) != 0 || *env.reads != 0 {
				t.Fatalf("%s on %s: err = %v", tool, tt.connection, err)
			}
			if strings.Contains(err.Error(), foreignProject) || strings.Contains(err.Error(), ownWorkflow) {
				t.Fatalf("%s named a target: %v", tool, err)
			}
		}
	}
	excluded := resolvedConnection()
	excluded.Exclude = []string{"project/" + foreignProject}
	for _, id := range []string{foreignProject, personalProject} {
		if _, err := selectFolders(excluded, id); err == nil || strings.Contains(err.Error(), foreignProject) {
			t.Fatalf("excluded project: %v", err)
		}
	}
}

func TestFolderDeleteIsOnlyOfferedByAToolsList(t *testing.T) {
	var calls []call
	env := newEnvironment(t, &calls, noRequest(t))
	if _, err := env.confirmed(foldersDelete.ID, "open", folderArgs(`,"folder_id":"F1"`)); err == nil {
		t.Fatal("delete without a tools list must be refused")
	}
	for _, profile := range folderProfiles {
		if contains(profile.Tools, foldersDelete.ID) {
			t.Fatalf("%s offers delete", profile.ID)
		}
	}
}

func TestFolderDeleteRefusesExcludedWorkflows(t *testing.T) {
	// The excluded workflow lies in childFolder, which lies below ownFolder.
	tree := `{"count":3,"data":[` + folderBody(ownFolder, "") + `,` + folderBody(childFolder, ownFolder) + `,` +
		folderBody(otherFolder, "") + `]}`
	circle := `{"count":3,"data":[` + folderBody(ownFolder, "") + `,` + folderBody(childFolder, otherFolder) + `,` +
		folderBody(otherFolder, childFolder) + `]}`
	inChild := `,"parentFolder":{"id":"` + childFolder + `"}`
	for name, tt := range map[string]struct {
		parent, list string
		status       int
		folder       string
		deleted      bool
	}{
		"below the folder": {inChild, tree, 200, ownFolder, false},
		"elsewhere":        {inChild, tree, 200, otherFolder, true},
		"top level":        {`,"parentFolder":null`, tree, 200, ownFolder, true},
		"gone":             {"", tree, 404, ownFolder, true},
		"not reported":     {"", tree, 200, ownFolder, false},
		"incomplete list":  {inChild, `{"count":3,"data":[]}`, 200, otherFolder, false},
		"circle":           {inChild, circle, 200, ownFolder, false},
	} {
		deleted := false
		handler := func(r *http.Request) (*http.Response, error) {
			switch {
			case r.Method == http.MethodDelete:
				deleted = true
				return jsonResponse(204, ""), nil
			case strings.HasPrefix(r.URL.Path, apiPath+"/workflows/"):
				return jsonResponse(tt.status, `{"id":"`+ownWorkflow+`"`+tt.parent+`}`), nil
			}
			return jsonResponse(200, tt.list), nil
		}
		resolved := resolvedConnection()
		resolved.Exclude = []string{"workflow/" + ownWorkflow}
		_, _, err := run(t, invokeFoldersDelete, resolved, folderArgs(`,"folder_id":"`+tt.folder+`"`), handler)
		if deleted != tt.deleted || tt.deleted != (err == nil) {
			t.Fatalf("%s: deleted = %t, err = %v", name, deleted, err)
		}
		if err != nil && strings.Contains(err.Error(), ownWorkflow) {
			t.Fatalf("%s named the workflow: %v", name, err)
		}
	}
}

func TestFolderChangeWithUnclearAnswerSaysSo(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   string
	}{{500, `{}`}, {200, `not json`}, {200, folderBody(otherFolder, "")}} {
		var calls []call
		env := newEnvironment(t, &calls, func(*http.Request) (*http.Response, error) {
			return jsonResponse(tt.status, tt.body), nil
		})
		_, err := env.confirmed(foldersUpdate.ID, "pdelete", folderArgs(`,"folder_id":"`+ownFolder+`","name":"x"`))
		if err == nil || !strings.HasSuffix(err.Error(), uncertain) || len(calls) != 1 {
			t.Fatalf("status %d: %v, %d calls", tt.status, err, len(calls))
		}
	}
	var calls []call
	env := newEnvironment(t, &calls, func(*http.Request) (*http.Response, error) { return jsonResponse(404, `{}`), nil })
	if _, err := env.invoke(foldersList.ID, "pdelete", folderArgs("")); classOf(err) != provider.ClassNotFound {
		t.Fatalf("older instance: %v", err)
	}
}
