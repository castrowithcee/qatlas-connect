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

// servePlanned is serveCreate with project connections; failAdd makes adding the issue to the project fail.
func servePlanned(t *testing.T, failAdd bool, drop ...string) (*fakeGitHub, *createFake, *application.Core, *int) {
	t.Helper()
	f, c, _, _ := serveCreate(t, drop...)
	rest := f.failure
	f.failure = func(w http.ResponseWriter, r *http.Request) bool {
		if requests := f.recorded(); failAdd &&
			strings.Contains(requests[len(requests)-1].document, "addProjectV2ItemById") {
			http.Error(w, `{"message":"boom"}`, http.StatusBadGateway)
			return true
		}
		return rest(w, r)
	}
	base := serve(t, f)
	cfg := createConfig(base)
	all := []config.Effect{config.EffectRead, config.EffectCreate, config.EffectUpdate}
	cfg.Connections["planner"] = config.Connection{Service: "gh", Credential: "gh-reader",
		Targets: []string{projectTarget, repoTarget, "repos/octo-org/other"}, Effects: all}
	cfg.Connections["planner-excluding"] = config.Connection{Service: "gh", Credential: "gh-reader",
		Targets: []string{projectTarget, "repos/octo-org/*"}, Exclude: []string{"repos/octo-org/secret"},
		Effects: all}
	reads := 0
	red := &redact.Redactor{}
	return f, c, application.New(registry(t), cfg, resolver(red, &reads), red), &reads
}

const plannedArguments = `{"repository":"octo-org/example","title":"Crash","type":"Bug","milestone":3,` +
	`"parent_number":40,"issue_fields":[{"field_id":"IF_text","text_value":"Backend"}],"fields":{"Status":"Todo"}}`

type plannedAnswer struct {
	Issue      *IssueRef           `json:"issue"`
	ItemID     string              `json:"item_id"`
	Fields     []FieldResult       `json:"fields"`
	Complete   bool                `json:"complete"`
	Error      string              `json:"error"`
	Applied    *AppliedIssueValues `json:"applied"`
	NotApplied []NotAppliedValue   `json:"not_applied"`
}

func planned(t *testing.T, core *application.Core, arguments string) plannedAnswer {
	t.Helper()
	result, err := invoke(t, core, projectIssuesCreate.ID, "planner", arguments, true)
	if err != nil {
		t.Fatal(err)
	}
	var answer plannedAnswer
	if err := json.Unmarshal(result, &answer); err != nil {
		t.Fatal(err)
	}
	return answer
}

// Type, milestone, field values, and parent travel in the one create request; status is never sent.
func TestPlannedIssueSetsEverythingInOneCreate(t *testing.T) {
	f, fake, core, _ := servePlanned(t, false)
	answer := planned(t, core, plannedArguments)
	body := createdBody(t, f)
	want := `{"issue_field_values":[{"field_id":2001,"value":"Backend"}],"milestone":3,` +
		`"parent_issue_id":5000,"title":"Crash","type":"Bug"}`
	if got, _ := json.Marshal(body); string(got) != want {
		t.Errorf("request = %s, want %s", got, want)
	}
	if fake.creates != 1 || !answer.Complete || answer.Error != "" || answer.ItemID == "" || answer.NotApplied != nil ||
		len(answer.Fields) != 1 || answer.Fields[0].Result != resultUpdated {
		t.Errorf("answer = %+v, creates = %d", answer, fake.creates)
	}
	applied, _ := json.Marshal(answer.Applied)
	sameJSON(t, "applied", applied, `{"type":"Bug","milestone":3,"parent":{"number":40},"issue_fields":["IF_text"]}`)
	if len(fake.parentSeen) != 1 || fake.parentSeen[0] != "/repos/octo-org/example/issues/40" {
		t.Errorf("parent read = %v, want the repository of the new issue", fake.parentSeen)
	}
}

// A value GitHub drops or cannot be read back makes the answer incomplete; the issue is added and never
// created twice.
func TestPlannedIssueNamesUnprovenValues(t *testing.T) {
	for _, tc := range []struct {
		name      string
		readFails bool
		result    string
	}{{"dropped", false, "not_set"}, {"unreadable", true, "not_verifiable"}} {
		_, fake, core, _ := servePlanned(t, false, "type")
		fake.readFails = tc.readFails
		answer := planned(t, core, plannedArguments)
		want := NotAppliedValue{Argument: "type", Result: tc.result, Tool: "github.issues.update"}
		if answer.Issue == nil || answer.Issue.Number != 101 || answer.ItemID == "" || answer.Complete ||
			!strings.Contains(answer.Error, "do not create it again") || len(answer.NotApplied) != 1 ||
			answer.NotApplied[0] != want || fake.creates != 1 {
			t.Errorf("%s: answer = %+v, creates = %d", tc.name, answer, fake.creates)
		}
	}
}

func TestPlannedIssueKeepsTheProofWhenTheAddFails(t *testing.T) {
	_, fake, core, _ := servePlanned(t, true, "milestone")
	answer := planned(t, core, plannedArguments)
	if answer.Issue == nil || answer.Issue.Number != 101 || answer.ItemID != "" || answer.Complete ||
		!strings.HasPrefix(answer.Error, "the issue was created but not added to the project") ||
		answer.Applied == nil || answer.Applied.Type != "Bug" || len(answer.NotApplied) != 1 ||
		answer.NotApplied[0].Argument != "milestone" || answer.Fields[0].Result != resultNotSent || fake.creates != 1 {
		t.Errorf("answer = %+v, creates = %d", answer, fake.creates)
	}
}

// A parent outside the targets or excluded, and every malformed value, is refused before the credential and
// the network; an unresolvable one before the create.
func TestPlannedIssueRefusesBeforeAnyCreate(t *testing.T) {
	with := func(extra string) string { return `{"repository":"octo-org/example","title":"x",` + extra + `}` }
	for _, tc := range []struct{ name, connection, arguments string }{
		{"parent outside the targets", "planner", with(`"parent_number":40,"parent_repository":"octo-org/blocked"`)},
		{"excluded parent", "planner-excluding", with(`"parent_number":40,"parent_repository":"octo-org/secret"`)},
		{"parent repository without number", "planner", with(`"parent_repository":"octo-org/example"`)},
		{"milestone zero", "planner", with(`"milestone":0`)},
		{"empty type", "planner", with(`"type":""`)},
		{"delete on create", "planner", with(`"issue_fields":[{"field_id":"IF_text","delete":true}]`)},
		{"status", "planner", with(`"status":"Todo"`)},
	} {
		f, fake, core, reads := servePlanned(t, false)
		_, err := invoke(t, core, projectIssuesCreate.ID, tc.connection, tc.arguments, true)
		if err == nil || *reads != 0 || len(f.recorded()) != 0 || fake.creates != 0 {
			t.Errorf("%s: err = %v, credential reads = %d, requests = %d", tc.name, err, *reads, len(f.recorded()))
		}
	}
	for _, extra := range []string{`"issue_fields":[{"field_id":"IF_nope","text_value":"a"}]`, `"parent_number":41`} {
		_, fake, core, _ := servePlanned(t, false)
		if _, err := invoke(t, core, projectIssuesCreate.ID, "planner", with(extra), true); err == nil || fake.creates != 0 {
			t.Errorf("%s: err = %v, creates = %d", extra, err, fake.creates)
		}
	}
}

// Without the new arguments the request and the answer are what they were before.
func TestPlannedIssueWithoutNewArgumentsIsUnchanged(t *testing.T) {
	f, _, core, _ := servePlanned(t, false)
	result, err := invoke(t, core, projectIssuesCreate.ID, "planner",
		`{"repository":"octo-org/example","title":"Crash","labels":["bug"]}`, true)
	if err != nil {
		t.Fatal(err)
	}
	// Resolve the project, create the issue, add it: nothing else is sent.
	if body := createdBody(t, f); fmt.Sprint(body) != "map[labels:[bug] title:Crash]" || len(f.recorded()) != 3 {
		t.Errorf("request = %+v, requests = %d", body, len(f.recorded()))
	}
	got := members(t, result)
	for _, name := range []string{"applied", "not_applied", "error"} {
		if _, has := got[name]; has {
			t.Errorf("answer holds %s: %s", name, result)
		}
	}
}
