package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// manageFake answers the REST routes of the issue fields, the account read, and the probe of an empty list.
type manageFake struct {
	f *fakeGitHub
	// probeCount is the field count a repository of the organization reports.
	probeCount int
	// changes holds the body of every REST change, keyed by method and path.
	changes []string
}

func (m *manageFake) route(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case r.URL.Path == "/api/v3/user":
		fmt.Fprint(w, `{"login":"OctoCat","type":"User"}`)
	case strings.HasSuffix(r.URL.Path, "/issue-fields") && r.Method == http.MethodPost,
		strings.Contains(r.URL.Path, "/issue-fields/") && r.Method == http.MethodPatch:
		requests := m.f.recorded()
		body, _ := json.Marshal(requests[len(requests)-1].body)
		m.changes = append(m.changes, r.Method+" "+r.URL.Path+" "+string(body))
		fmt.Fprint(w, `{"id":7001,"node_id":"IFSS_select","name":"Size","data_type":"single_select",`+
			`"visibility":"restricted","options":[{"id":11,"name":"Small","color":"green","priority":1}]}`)
	default:
		return false
	}
	return true
}

func manageCore(t *testing.T, m *manageFake, reads *int) (*fakeGitHub, *application.Core) {
	t.Helper()
	f := &fakeGitHub{issueFields: []fakeIssueFieldDef{
		{id: "IF_text", name: "Note", dataType: "TEXT", visibility: "ALL", numeric: "7000"},
		{id: "IFSS_select", name: "Size", dataType: "SINGLE_SELECT", visibility: "ALL", numeric: "7001",
			options: []fakeIssueFieldOption{
				{id: "IFSSO_small", name: "Small", color: "GREEN", description: "tiny", numeric: "11"},
				{id: "IFSSO_large", name: "Large", color: "RED", numeric: "12"},
			}},
	}}
	m.f, f.failure = f, m.route
	cfg := targetsConfig(serve(t, f))
	add := func(name string, targets, excludes []string) {
		cfg.Connections[name] = config.Connection{Service: "gh", Credential: "gh-reader", Effects: config.Effects(),
			Targets: targets, Exclude: excludes, Tools: issueFieldOwnerToolIDs}
	}
	add("fields", []string{"users/octocat", "users/hubot", "orgs/octo-org"}, nil)
	add("fields-repo", []string{"repos/octo-org/example"}, nil)
	add("fields-excluded", nil, []string{"orgs/octo-org"})
	red := &redact.Redactor{}
	return f, application.New(registry(t), cfg, resolver(red, reads), red)
}

func TestIssueFieldsCreateForAUserAndAnOrganization(t *testing.T) {
	m := &manageFake{}
	_, core := manageCore(t, m, nil)
	for owner, path := range map[string]string{"users/octocat": "/api/v3/user/issue-fields",
		"orgs/octo-org": "/api/v3/orgs/octo-org/issue-fields"} {
		m.changes = nil
		result, err := invoke(t, core, issueFieldsCreate.ID, "fields", `{"owner":"`+owner+`","name":"Size",`+
			`"data_type":"single_select","options":[{"name":"Small","color":"green"},{"name":"Large","color":"red"}]}`,
			true)
		if err != nil || !strings.Contains(string(result), `"owner":"`+owner+`"`) ||
			!strings.Contains(string(result), `"id":"IFSS_select"`) {
			t.Fatalf("%s: %s, %v", owner, result, err)
		}
		want := "POST " + path + ` {"data_type":"single_select","name":"Size","options":[` +
			`{"color":"green","name":"Small","priority":1},{"color":"red","name":"Large","priority":2}]}`
		if len(m.changes) != 1 || m.changes[0] != want {
			t.Errorf("%s: changes = %q, want %q", owner, m.changes, want)
		}
	}
}

func TestIssueFieldsUpdateKeepsEveryOptionID(t *testing.T) {
	m := &manageFake{}
	_, core := manageCore(t, m, nil)
	for _, tt := range []struct{ owner, arguments, want string }{
		{"orgs/octo-org", `"options":[{"id":"IFSSO_small","name":"Tiny"},{"id":"IFSSO_large","name":"Large"}]`,
			`PATCH /api/v3/orgs/octo-org/issue-fields/7001 {"options":[` +
				`{"color":"green","description":"tiny","id":11,"name":"Tiny","priority":1},` +
				`{"color":"red","id":12,"name":"Large","priority":2}]}`},
		{"users/octocat", `"options":[{"id":"IFSSO_large","name":"Large"},{"name":"Huge","color":"blue"}],` +
			`"remove_option_ids":["IFSSO_small"]`,
			`PATCH /api/v3/user/issue-fields/7001 {"options":[` +
				`{"color":"red","id":12,"name":"Large","priority":1},{"color":"blue","name":"Huge","priority":2}]}`},
	} {
		m.changes = nil
		_, err := invoke(t, core, issueFieldsUpdate.ID, "fields",
			`{"owner":"`+tt.owner+`","field_id":"IFSS_select",`+tt.arguments+`}`, true)
		if err != nil || len(m.changes) != 1 || m.changes[0] != tt.want {
			t.Errorf("%s: %v, changes = %q, want %q", tt.owner, err, m.changes, tt.want)
		}
	}
}

func TestIssueFieldsUpdateRefusesBeforeAnyChange(t *testing.T) {
	m := &manageFake{}
	_, core := manageCore(t, m, nil)
	const large = `{"id":"IFSSO_large","name":"Large"}`
	for name, arguments := range map[string]string{
		"an omitted option":    `"field_id":"IFSS_select","options":[` + large + `]`,
		"an option without id": `"field_id":"IFSS_select","options":[{"name":"Small","color":"green"},` + large + `]`,
		"an unknown option id": `"field_id":"IFSS_select","options":[{"id":"IFSSO_other","name":"x"},` + large + `]`,
		"kept and removed": `"field_id":"IFSS_select","options":[{"id":"IFSSO_small","name":"Small"},` + large +
			`],"remove_option_ids":["IFSSO_small"]`,
		"options of a text field": `"field_id":"IF_text","options":[{"name":"x","color":"red"}]`,
		"a foreign field":         `"field_id":"IFSS_foreign","name":"x"`,
	} {
		_, err := invoke(t, core, issueFieldsUpdate.ID, "fields", `{"owner":"orgs/octo-org",`+arguments+`}`, true)
		if !isInvalidRequest(err) || len(m.changes) != 0 {
			t.Errorf("%s: err = %v, changes = %q", name, err, m.changes)
		}
	}
}

func TestIssueFieldsChangesAreBoundToTheOwner(t *testing.T) {
	m := &manageFake{}
	reads := 0
	f, core := manageCore(t, m, &reads)
	for _, tt := range []struct{ name, connection, owner string }{
		{"an owner outside the targets", "fields", "orgs/other"},
		{"a repository target only", "fields-repo", "orgs/octo-org"},
		{"an excluded owner", "fields-excluded", "orgs/octo-org"},
		{"another user account", "fields", "users/hubot"},
	} {
		for id, arguments := range map[string]string{
			issueFieldsCreate.ID: `"name":"x","data_type":"text"`,
			issueFieldsUpdate.ID: `"field_id":"IF_text","name":"x"`,
		} {
			reads = 0
			before := len(f.recorded())
			_, err := invoke(t, core, id, tt.connection, `{"owner":"`+tt.owner+`",`+arguments+`}`, true)
			if !isInvalidRequest(err) || len(m.changes) != 0 {
				t.Errorf("%s %s: err = %v, changes = %q", tt.name, id, err, m.changes)
			}
			if tt.owner != "users/hubot" && (reads != 0 || len(f.recorded()) != before) {
				t.Errorf("%s %s reached the credential or GitHub", tt.name, id)
			}
		}
	}
	_, err := invoke(t, core, issueFieldsCreate.ID, "fields", `{"owner":"orgs/octo-org","name":"x","data_type":"text"}`, false)
	if _, ok := err.(*application.ConfirmationRequiredError); !ok || len(m.changes) != 0 {
		t.Errorf("unconfirmed: err = %v", err)
	}
	if !issueFieldsCreate.RequiresToolAllowList || !issueFieldsUpdate.RequiresToolAllowList {
		t.Error("the field changes must be listed only")
	}
}

func TestIssueFieldsListOfAUserAndOfAHiddenOrganization(t *testing.T) {
	m := &manageFake{}
	f, core := manageCore(t, m, nil)
	result, err := invoke(t, core, issueFieldsList.ID, "fields", `{"owner":"users/octocat"}`, false)
	if err != nil || !strings.Contains(string(result), `"id":"IFSS_select"`) ||
		!strings.Contains(string(result), `"owner":"users/octocat"`) {
		t.Fatalf("user list = %s, %v", result, err)
	}

	f.issueFields = nil
	f.failure = func(w http.ResponseWriter, _ *http.Request) bool {
		requests := f.recorded()
		if !strings.Contains(requests[len(requests)-1].document, "totalCount") {
			return false
		}
		fmt.Fprintf(w, `{"data":{"organization":{"repositories":{"nodes":[{"issueFields":{"totalCount":%d}}]}}}}`,
			m.probeCount)
		return true
	}

	empty, err := invoke(t, core, issueFieldsList.ID, "fields", `{"organization":"orgs/octo-org"}`, false)
	if err != nil || !strings.Contains(string(empty), `"has_more":false`) {
		t.Fatalf("an organization without fields = %s, %v", empty, err)
	}
	m.probeCount = 6
	_, err = invoke(t, core, issueFieldsList.ID, "fields", `{"organization":"orgs/octo-org"}`, false)
	if classOf(err) != provider.ClassPermission || !strings.Contains(err.Error(), "pass repository") {
		t.Errorf("hidden fields: err = %v", err)
	}
}
