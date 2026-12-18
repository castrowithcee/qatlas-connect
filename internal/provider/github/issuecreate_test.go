package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// createFake answers the issue routes of github.issues.create like GitHub: it creates issue 101, and shows
// every value of the request in its answer except those named in drop (type, milestone, parent, or an
// issue field's numeric id), the way GitHub silently drops them. A later read of issue 101 answers the same,
// or fails with readFails. With createFails the create ends in a server error.
type createFake struct {
	drop        map[string]bool
	readFails   bool
	createFails bool
	created     map[string]any
	creates     int
	f           *fakeGitHub
	parentSeen  []string
}

func (c *createFake) route(w http.ResponseWriter, r *http.Request) bool {
	path := strings.TrimPrefix(r.URL.Path, "/api/v3")
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && path == "/repos/octo-org/example/issues":
		c.creates++
		if c.createFails {
			http.Error(w, `{"message":"boom"}`, http.StatusBadGateway)
			return true
		}
		// The server already consumed the body and recorded it decoded.
		requests := c.f.recorded()
		c.created = c.answer(requests[len(requests)-1].body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(c.created)
	case r.Method == http.MethodGet && path == "/repos/octo-org/example/issues/101":
		if c.readFails {
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
			return true
		}
		_ = json.NewEncoder(w).Encode(c.created)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/repos/octo-org/") && strings.Contains(path, "/issues/40"):
		c.parentSeen = append(c.parentSeen, path)
		fmt.Fprint(w, `{"number":40,"id":5000,"node_id":"I_parent","title":"Parent","state":"open",`+
			`"assignees":[],"labels":[],"html_url":"https://github.com/octo-org/example/issues/40"}`)
	default:
		return false
	}
	return true
}

func (c *createFake) answer(body map[string]any) map[string]any {
	issue := map[string]any{"number": 101, "id": 9001, "node_id": "I_created", "title": body["title"],
		"state": "open", "body": "", "assignees": []any{}, "labels": []any{},
		"html_url": "https://github.com/octo-org/example/issues/101"}
	if name, ok := body["type"].(string); ok && !c.drop["type"] {
		issue["type"] = map[string]any{"name": name}
	}
	if number, ok := body["milestone"].(float64); ok && !c.drop["milestone"] {
		issue["milestone"] = map[string]any{"number": number, "title": "v1"}
	}
	if id, ok := body["parent_issue_id"].(float64); ok && id == 5000 && !c.drop["parent"] {
		issue["parent_issue_url"] = "https://api.github.com/repos/octo-org/example/issues/40"
	}
	var values []any
	given, _ := body["issue_field_values"].([]any)
	for _, raw := range given {
		entry := raw.(map[string]any)
		id := fmt.Sprint(entry["field_id"])
		if c.drop[id] {
			continue
		}
		shown := map[string]any{"issue_field_id": entry["field_id"], "value": entry["value"]}
		if _, ok := entry["value"].(string); ok && id == "2002" {
			shown["single_select_option"] = map[string]any{"name": entry["value"]}
		}
		if id == "2003" {
			shown["value"] = "other" // a different value than requested
		}
		values = append(values, shown)
	}
	issue["issue_field_values"] = values
	return issue
}

func createConfig(base string) *config.Config {
	cfg := coreConfig(base)
	all := []config.Effect{config.EffectRead, config.EffectCreate, config.EffectUpdate}
	cfg.Connections["writer"] = config.Connection{Service: "gh", Credential: "gh-reader", Target: repoTarget,
		Effects: all}
	cfg.Connections["scoped"] = config.Connection{Service: "gh", Credential: "gh-reader",
		Targets: []string{"repos/octo-org/example", "repos/octo-org/other"}, Effects: all}
	cfg.Connections["excluding"] = config.Connection{Service: "gh", Credential: "gh-reader",
		Targets: []string{"repos/octo-org/*"}, Exclude: []string{"repos/octo-org/secret"}, Effects: all}
	return cfg
}

func serveCreate(t *testing.T, drop ...string) (*fakeGitHub, *createFake, *application.Core, *int) {
	t.Helper()
	c := &createFake{drop: map[string]bool{}}
	for _, name := range drop {
		c.drop[name] = true
	}
	f := &fakeGitHub{failure: c.route, issueFields: []fakeIssueFieldDef{
		{id: "IF_text", name: "Component", dataType: "TEXT", visibility: "ALL", numeric: "2001"},
		{id: "IF_select", name: "Priority", dataType: "SINGLE_SELECT", visibility: "ALL", numeric: "2002",
			options: []fakeIssueFieldOption{{id: "IFO_1", name: "P1"}, {id: "IFO_2", name: "P2"}}},
		{id: "IF_other", name: "Team", dataType: "TEXT", visibility: "ALL", numeric: "2003"},
		{id: "IF_multi", name: "Areas", dataType: "MULTI_SELECT", visibility: "ALL", numeric: "2004",
			options: []fakeIssueFieldOption{{id: "IFO_a", name: "A"}, {id: "IFO_b", name: "B"}}},
	}}
	c.f = f
	base := serve(t, f)
	reads := 0
	red := &redact.Redactor{}
	return f, c, application.New(registry(t), createConfig(base), resolver(red, &reads), red), &reads
}

const allCreateArguments = `{"title":"Crash","type":"Bug","milestone":3,"parent_number":40,` +
	`"issue_fields":[{"field_id":"IF_text","text_value":"Backend"},` +
	`{"field_id":"IF_select","single_select_option_id":"IFO_2"},` +
	`{"field_id":"IF_multi","multi_select_option_ids":["IFO_a","IFO_b"]}]}`

func createdBody(t *testing.T, f *fakeGitHub) map[string]any {
	t.Helper()
	for _, request := range f.recorded() {
		if request.method == http.MethodPost && strings.HasSuffix(request.path, "/issues") {
			return request.body
		}
	}
	t.Fatal("no create request was recorded")
	return nil
}

// One call creates the issue with type, milestone, field values, and parent, in the REST form, and the
// answer names every value as applied.
func TestIssuesCreateSetsEverythingInOneRequest(t *testing.T) {
	f, _, core, _ := serveCreate(t)
	result, err := invoke(t, core, issuesCreate.ID, "writer", allCreateArguments, true)
	if err != nil {
		t.Fatal(err)
	}
	body := createdBody(t, f)
	if body["type"] != "Bug" || body["milestone"] != float64(3) || body["parent_issue_id"] != float64(5000) {
		t.Errorf("request = %+v", body)
	}
	want := `[{"field_id":2001,"value":"Backend"},{"field_id":2002,"value":"P2"},{"field_id":2004,"value":["A","B"]}]`
	if got, _ := json.Marshal(body["issue_field_values"]); string(got) != want {
		t.Errorf("issue_field_values = %s, want %s", got, want)
	}
	posts := 0
	for _, request := range f.recorded() {
		if request.method == http.MethodPost && strings.HasSuffix(request.path, "/issues") {
			posts++
		}
	}
	if posts != 1 {
		t.Errorf("create requests = %d, want 1", posts)
	}
	var answer map[string]json.RawMessage
	_ = json.Unmarshal(result, &answer)
	sameJSON(t, "applied", answer["applied"], `{"type":"Bug","milestone":3,"parent":{"number":40},`+
		`"issue_fields":["IF_text","IF_select","IF_multi"]}`)
	if _, has := answer["not_applied"]; has || string(answer["number"]) != "101" {
		t.Errorf("answer = %s", result)
	}
}

// A value GitHub silently dropped is named with the issue number, the tool that sets it, and nothing is
// created twice; a field whose shown value differs from the requested one counts as not set.
func TestIssuesCreateNamesEveryValueGitHubDropped(t *testing.T) {
	for _, tc := range []struct{ drop, argument, field, tool string }{
		{"type", "type", "", "github.issues.update"},
		{"milestone", "milestone", "", "github.issues.update"},
		{"parent", "parent", "", "github.sub-issues.add"},
		{"2001", "issue_fields", "IF_text", "github.issue-fields.set"},
	} {
		_, fake, core, _ := serveCreate(t, tc.drop)
		result, err := invoke(t, core, issuesCreate.ID, "writer", allCreateArguments, true)
		if err != nil {
			t.Fatalf("%s: %v", tc.drop, err)
		}
		var answer struct {
			Number     int               `json:"number"`
			NotApplied []NotAppliedValue `json:"not_applied"`
		}
		_ = json.Unmarshal(result, &answer)
		want := NotAppliedValue{Argument: tc.argument, FieldID: tc.field, Result: "not_set", Tool: tc.tool}
		if answer.Number != 101 || len(answer.NotApplied) != 1 || answer.NotApplied[0] != want {
			t.Errorf("%s: answer = %s", tc.drop, result)
		}
		if fake.creates != 1 {
			t.Errorf("%s: creates = %d, want 1", tc.drop, fake.creates)
		}
	}

	// The shown value of IF_other differs from the requested one.
	_, _, core, _ := serveCreate(t)
	result, err := invoke(t, core, issuesCreate.ID, "writer",
		`{"title":"Crash","issue_fields":[{"field_id":"IF_other","text_value":"Backend"}]}`, true)
	if err != nil || !strings.Contains(string(result), `"field_id":"IF_other"`) ||
		!strings.Contains(string(result), `"result":"not_set"`) {
		t.Errorf("a differing value = %s, %v", result, err)
	}
}

// When the read after the create fails, the call still succeeds with the number and not_verifiable, and the
// create is never repeated.
func TestIssuesCreateWithUnclearResultNeverRepeats(t *testing.T) {
	_, fake, core, _ := serveCreate(t, "type")
	fake.readFails = true
	result, err := invoke(t, core, issuesCreate.ID, "writer", allCreateArguments, true)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Number     int               `json:"number"`
		NotApplied []NotAppliedValue `json:"not_applied"`
	}
	_ = json.Unmarshal(result, &answer)
	if answer.Number != 101 || len(answer.NotApplied) != 1 || answer.NotApplied[0].Result != "not_verifiable" ||
		answer.NotApplied[0].Tool != "github.issues.update" || fake.creates != 1 {
		t.Errorf("answer = %s, creates = %d", result, fake.creates)
	}
}

// A create whose outcome is unknown fails the call and is sent once.
func TestIssuesCreateIsNotRepeatedAfterAServerError(t *testing.T) {
	_, fake, core, _ := serveCreate(t)
	fake.createFails = true
	if _, err := invoke(t, core, issuesCreate.ID, "writer", allCreateArguments, true); err == nil || fake.creates != 1 {
		t.Errorf("err = %v, creates = %d, want an error after one create", err, fake.creates)
	}
}

func TestIssuesCreateTakesAnEmptySelectionAsSet(t *testing.T) {
	_, _, core, _ := serveCreate(t, "2004")
	result, err := invoke(t, core, issuesCreate.ID, "writer",
		`{"title":"x","issue_fields":[{"field_id":"IF_multi","multi_select_option_ids":[]}]}`, true)
	if err != nil || strings.Contains(string(result), "not_applied") {
		t.Errorf("an empty selection = %s, %v", result, err)
	}
}

// The parent is read before the issue exists, and a parent or repository outside the targets, or in an
// excluded repository, or a malformed value, never reaches GitHub or the credential.
func TestIssuesCreateRefusesBeforeAnyCreate(t *testing.T) {
	for _, tc := range []struct{ name, connection, arguments string }{
		{"parent outside the targets", "scoped",
			`{"repository":"octo-org/example","title":"x","parent_number":40,"parent_repository":"octo-org/blocked"}`},
		{"excluded parent", "excluding",
			`{"repository":"octo-org/example","title":"x","parent_number":40,"parent_repository":"octo-org/secret"}`},
		{"repository outside the targets", "scoped", `{"repository":"octo-org/blocked","title":"x","type":"Bug"}`},
		{"parent repository without number", "writer", `{"title":"x","parent_repository":"octo-org/example"}`},
		{"delete on create", "writer", `{"title":"x","issue_fields":[{"field_id":"IF_text","delete":true}]}`},
		{"two values in one entry", "writer",
			`{"title":"x","issue_fields":[{"field_id":"IF_text","text_value":"a","number_value":1}]}`},
		{"the same field twice", "writer", `{"title":"x","issue_fields":[` +
			`{"field_id":"IF_text","text_value":"a"},{"field_id":"IF_text","text_value":"b"}]}`},
	} {
		f, fake, core, reads := serveCreate(t)
		_, err := invoke(t, core, issuesCreate.ID, tc.connection, tc.arguments, true)
		if err == nil || *reads != 0 || len(f.recorded()) != 0 || fake.creates != 0 {
			t.Errorf("%s: err = %v, credential reads = %d, requests = %d", tc.name, err, *reads, len(f.recorded()))
		}
	}
}

// An unknown field, a value of the wrong kind, an unknown option, and a parent that fails to read stop the
// call before the create request.
func TestIssuesCreateStopsOnUnresolvableValuesBeforeTheCreate(t *testing.T) {
	for _, tc := range []struct{ name, arguments string }{
		{"unknown field", `{"title":"x","issue_fields":[{"field_id":"IF_nope","text_value":"a"}]}`},
		{"wrong kind", `{"title":"x","issue_fields":[{"field_id":"IF_text","number_value":1}]}`},
		{"unknown option", `{"title":"x","issue_fields":[{"field_id":"IF_select","single_select_option_id":"IFO_9"}]}`},
		{"parent that does not exist", `{"title":"x","parent_number":41}`},
	} {
		_, fake, core, _ := serveCreate(t)
		_, err := invoke(t, core, issuesCreate.ID, "writer", tc.arguments, true)
		if err == nil || fake.creates != 0 {
			t.Errorf("%s: err = %v, creates = %d", tc.name, err, fake.creates)
		}
	}
	_, fake, core, _ := serveCreate(t)
	if _, err := invoke(t, core, issuesCreate.ID, "scoped",
		`{"repository":"octo-org/example","title":"x","parent_number":40,"parent_repository":"octo-org/other"}`,
		true); err != nil || len(fake.parentSeen) != 1 || fake.parentSeen[0] != "/repos/octo-org/other/issues/40" {
		t.Errorf("a parent in another allowed repository: err = %v, read = %v", err, fake.parentSeen)
	}
}

// Without the new arguments the request and the answer are what they were before.
func TestIssuesCreateWithoutNewArgumentsIsUnchanged(t *testing.T) {
	f, _, core, _ := serveCreate(t)
	result, err := invoke(t, core, issuesCreate.ID, "writer", `{"title":"Crash","labels":["bug"]}`, true)
	if err != nil {
		t.Fatal(err)
	}
	if body := createdBody(t, f); fmt.Sprint(body) != "map[labels:[bug] title:Crash]" || len(f.recorded()) != 1 {
		t.Errorf("request = %+v, requests = %d", body, len(f.recorded()))
	}
	for _, name := range []string{"applied", "not_applied"} {
		if _, has := members(t, result)[name]; has {
			t.Errorf("answer holds %s: %s", name, result)
		}
	}
}
