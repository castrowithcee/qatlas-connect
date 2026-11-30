package github

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func statusWriteConfig(base string) *config.Config {
	cfg := relationConfig(base)
	cfg.Connections["listed"] = config.Connection{Service: "gh", Credential: "gh-reader", Target: repoTarget,
		Effects: config.Effects(), Tools: []string{commitStatusesCreate.ID}}
	return cfg
}

func statusWriteCore(t *testing.T, status int, body string) (*fakeGitHub, *application.Core, *int) {
	t.Helper()
	f := &fakeGitHub{}
	f.failure = func(w http.ResponseWriter, _ *http.Request) bool {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, body)
		return true
	}
	reads := 0
	red := &redact.Redactor{}
	return f, application.New(registry(t), statusWriteConfig(serve(t, f)), resolver(red, &reads), red), &reads
}

const statusCreateArguments = `{"sha":"` + relSHA + `","state":"success","context":"ci/build",` +
	`"description":"Checks passed","target_url":"https://ci.example.com/1"}`

func TestCommitStatusCreateIsListedOnlyConfirmedAndSendsOnePost(t *testing.T) {
	f, core, _ := statusWriteCore(t, http.StatusCreated, documentedCommitStatus)
	if _, err := invoke(t, core, commitStatusesCreate.ID, "listed", statusCreateArguments, false); err == nil {
		t.Error("create without confirmation succeeded")
	}
	if _, err := invoke(t, core, commitStatusesCreate.ID, "repo", statusCreateArguments, true); err == nil {
		t.Error("create through a connection that does not list the tool succeeded")
	}
	if len(f.recorded()) != 0 {
		t.Fatalf("a refused call reached GitHub: %v", f.recorded())
	}
	got, err := invoke(t, core, commitStatusesCreate.ID, "listed", statusCreateArguments, true)
	if err != nil {
		t.Fatal(err)
	}
	coversSchema(t, commitStatusesCreate.ID, got)
	request := lastRequest(t, f)
	if len(f.recorded()) != 1 || request.method != http.MethodPost ||
		request.path != "/api/v3/repos/octo-org/example/statuses/"+relSHA {
		t.Fatalf("requests = %+v, want one POST", f.recorded())
	}
	if len(request.body) != 4 || request.body["state"] != "success" || request.body["context"] != "ci/build" ||
		request.body["description"] != "Checks passed" || request.body["target_url"] != "https://ci.example.com/1" {
		t.Errorf("body = %v", request.body)
	}
	wantMembers(t, "status", members(t, got), map[string]string{"id": `1`, "state": `"success"`,
		"context": `"continuous-integration/example"`})
}

func TestCommitStatusCreateRefusesBadArgumentsBeforeTheSecret(t *testing.T) {
	f, core, reads := statusWriteCore(t, http.StatusCreated, documentedCommitStatus)
	for _, argument := range []string{`{}`, `{"state":"success"}`, `{"sha":"` + relSHA + `"}`,
		`{"sha":"main","state":"success"}`, `{"sha":"` + relSHA + `","state":"warning"}`,
		`{"sha":"` + relSHA + `","state":"success","context":""}`,
		`{"sha":"` + relSHA + `","state":"success","context":"` + strings.Repeat("c", 256) + `"}`,
		`{"sha":"` + relSHA + `","state":"success","description":"` + strings.Repeat("d", 141) + `"}`,
		`{"sha":"` + relSHA + `","state":"success","description":"a\u0001b"}`,
		`{"sha":"` + relSHA + `","state":"success","target_url":"ftp://ci.example.com/1"}`,
		`{"sha":"` + relSHA + `","state":"success","target_url":"https:///x"}`,
		`{"sha":"` + relSHA + `","state":"success","extra":1}`} {
		if _, err := invoke(t, core, commitStatusesCreate.ID, "listed", argument, true); err == nil {
			t.Errorf("%s was accepted", argument)
		}
	}
	if *reads != 0 || len(f.recorded()) != 0 {
		t.Errorf("a refused call resolved the secret (%d) or reached GitHub (%d)", *reads, len(f.recorded()))
	}
}

func TestCommitStatusCreateNamesTheCauseAndNeverRepeats(t *testing.T) {
	for status, want := range map[int]string{http.StatusForbidden: "repo:status",
		http.StatusNotFound: "", http.StatusUnprocessableEntity: "nothing was set",
		http.StatusBadGateway: ""} {
		f, core, _ := statusWriteCore(t, status, `{"message":"`+providerCanary+`"}`)
		_, err := invoke(t, core, commitStatusesCreate.ID, "listed", statusCreateArguments, true)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), providerCanary) {
			t.Errorf("status %d = %v, want %q without provider text", status, err, want)
		}
		if len(f.recorded()) != 1 {
			t.Errorf("status %d sent %d requests, want one", status, len(f.recorded()))
		}
	}
	_, core, _ := statusWriteCore(t, http.StatusCreated, `{"state":"success"}`)
	if _, err := invoke(t, core, commitStatusesCreate.ID, "listed", statusCreateArguments, true); classOf(err) != provider.ClassInvalidResponse {
		t.Errorf("an answer without id = %v, want an invalid response", err)
	}
}
