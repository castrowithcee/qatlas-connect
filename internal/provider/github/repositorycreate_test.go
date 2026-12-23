package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// repositoryCreateFake answers both create routes and the team read; extra joins the created repository.
func repositoryCreateFake(t *testing.T, extra string) (*fakeGitHub, string) {
	t.Helper()
	f := &fakeGitHub{}
	f.failure = func(w http.ResponseWriter, req *http.Request) bool {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodGet && req.URL.Path == "/api/v3/orgs/octo-org/teams/design":
			fmt.Fprint(w, `{"id":42,"slug":"design"}`)
		case req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/api/v3/orgs/octo-org/teams/"):
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"message":"Not Found"}`)
		case req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/repos"):
			owner, kind := "octocat", "User"
			if strings.HasPrefix(req.URL.Path, "/api/v3/orgs/") {
				owner, kind = "octo-org", "Organization"
			}
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"full_name":"%s/x","private":true,"owner":{"login":%q,"type":%q}%s}`,
				owner, owner, kind, extra)
		default:
			return false
		}
		return true
	}
	return f, serve(t, f)
}

func repositoryCreateCore(t *testing.T, base string, reads *int) *application.Core {
	red := &redact.Redactor{}
	cfg := repositoriesConfig(base)
	grants := cfg.Connections["org"]
	grants.Tools = []string{repositoriesCreate.ID, teamRepositoriesSet.ID, customPropertiesSet.ID}
	cfg.Connections["org-grants"] = grants
	return application.New(registry(t), cfg, resolver(red, reads), red)
}

func TestRepositoriesCreateSendsEverySetting(t *testing.T) {
	f, base := repositoryCreateFake(t, "")
	reads := 0
	core := repositoryCreateCore(t, base, &reads)

	const common = `"homepage":"https://example.invalid","has_issues":false,"has_projects":false,` +
		`"has_wiki":false,"has_downloads":false,"is_template":true,"gitignore_template":"Go",` +
		`"license_template":"mit","allow_squash_merge":true,"allow_merge_commit":false,` +
		`"allow_rebase_merge":false,"allow_auto_merge":true,"delete_branch_on_merge":true,` +
		`"squash_merge_commit_title":"PR_TITLE","squash_merge_commit_message":"BLANK",` +
		`"merge_commit_title":"MERGE_MESSAGE","merge_commit_message":"PR_TITLE","hash_algorithm":"sha256"`
	for _, tt := range []struct{ connection, arguments, want string }{
		{"open", `{"name":"x","has_discussions":true,` + common + `}`,
			`{"name":"x","private":true,"has_discussions":true,` + common + `}`},
		{"org-grants", `{"name":"x","team":"design","properties":[{"property_name":"team","value":"atlas"},` +
			`{"property_name":"tags","value":["a","b"]}],` + common + `}`,
			`{"name":"x","private":true,"team_id":42,"custom_properties":{"team":"atlas","tags":["a","b"]},` + common + `}`},
		{"open", `{"name":"x"}`, `{"name":"x","private":true}`},
		{"org", `{"name":"x"}`, `{"name":"x","private":true}`},
	} {
		if _, err := invoke(t, core, repositoriesCreate.ID, tt.connection, tt.arguments, true); err != nil {
			t.Fatalf("%s %s = %v", tt.connection, tt.arguments, err)
		}
		requests := f.recorded()
		var want map[string]any
		if err := json.Unmarshal([]byte(tt.want), &want); err != nil {
			t.Fatal(err)
		}
		if got := requests[len(requests)-1].body; !reflect.DeepEqual(got, want) {
			t.Errorf("%s body = %v, want %v", tt.connection, got, want)
		}
	}
}

func TestRepositoriesCreateRefusesBadSettingsBeforeIO(t *testing.T) {
	f, base := repositoryCreateFake(t, "")
	reads := 0
	core := repositoryCreateCore(t, base, &reads)
	for _, tt := range []struct{ connection, arguments string }{
		{"org", `{"name":"x","has_discussions":true}`},
		{"open", `{"name":"x","team":"design"}`},
		{"open", `{"name":"x","properties":[]}`},
		{"org", `{"name":"x","team":"design"}`},
		{"org", `{"name":"x","properties":[{"property_name":"a","value":"1"}]}`},
		{"org-grants", `{"name":"x","team":"a/b"}`},
		{"org", `{"name":"x","team_id":42}`},
		{"org", `{"name":"x","homepage":"a\nb"}`},
		{"org", `{"name":"x","squash_merge_commit_message":"BLANK"}`},
		{"org", `{"name":"x","merge_commit_message":"BLANK"}`},
		{"org", `{"name":"x","merge_commit_title":"OTHER"}`},
		{"org", `{"name":"x","hash_algorithm":"md5"}`},
		{"org", `{"name":"x","allow_merge_commit":false,"allow_squash_merge":false,"allow_rebase_merge":false}`},
		{"org-grants", `{"name":"x","properties":[{"property_name":"a","value":"1"},{"property_name":"a","value":"2"}]}`},
	} {
		reads = 0
		before := len(f.recorded())
		if _, err := invoke(t, core, repositoriesCreate.ID, tt.connection, tt.arguments, true); !isInvalidRequest(err) {
			t.Errorf("%s %s = %v, want an invalid request", tt.connection, tt.arguments, err)
		}
		if reads != 0 || len(f.recorded()) != before {
			t.Errorf("%s %s reached the credential or GitHub", tt.connection, tt.arguments)
		}
	}

	// A team the organization does not hold is found by one read and nothing is created.
	before := len(f.recorded())
	_, err := invoke(t, core, repositoriesCreate.ID, "org-grants", `{"name":"x","team":"other"}`, true)
	if sent := f.recorded()[before:]; !isInvalidRequest(err) || len(sent) != 1 || sent[0].method != http.MethodGet {
		t.Errorf("an unknown team = %v (requests %+v), want an invalid request after one read", err, sent)
	}
}

func TestRepositoriesCreateNamesSettingsGitHubDidNotApply(t *testing.T) {
	_, base := repositoryCreateFake(t, `,"has_wiki":true,"has_issues":false,"homepage":null,`+
		`"custom_properties":{"a":"1","other":"default"}`)
	reads := 0
	core := repositoryCreateCore(t, base, &reads)
	result, err := invoke(t, core, repositoriesCreate.ID, "org-grants", `{"name":"x","has_wiki":false,"has_issues":false,`+
		`"homepage":"https://example.invalid","license_template":"mit",`+
		`"properties":[{"property_name":"a","value":"2"}]}`, true)
	if err != nil || !strings.Contains(string(result), `"not_applied":["has_wiki","homepage","properties"]`) {
		t.Fatalf("create = %s, %v", result, err)
	}
	result, err = invoke(t, core, repositoriesCreate.ID, "org-grants",
		`{"name":"x","has_issues":false,"properties":[{"property_name":"a","value":"1"}]}`, true)
	if err != nil || strings.Contains(string(result), "not_applied") {
		t.Fatalf("an applied create = %s, %v", result, err)
	}
}
