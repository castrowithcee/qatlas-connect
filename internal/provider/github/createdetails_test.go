package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// teamCreateConfig adds a connection that releases the team link to the lifecycle connections.
func teamCreateConfig(base string) *config.Config {
	cfg := lifecycleConfig(base)
	cfg.Connections["team"] = connectionOf(config.Connection{Service: "gh", Credential: "gh-reader",
		Targets: []string{"orgs/octo-org", repoTarget}}, config.Effects(), []string{projectsCreate.ID, teamsLink.ID})
	cfg.Connections["team-open"] = connectionOf(config.Connection{Service: "gh", Credential: "gh-reader"},
		config.Effects(), []string{projectsCreate.ID, teamsLink.ID})
	return cfg
}

// The links of a new project are resolved first and travel in the one create; a link GitHub does not show is
// named, never reported as set.
func TestProjectCreateWithLinks(t *testing.T) {
	for _, tt := range []struct {
		name, linked, want string
	}{
		{"both set", `"repositories":{"nodes":[{"id":"R_example"}]},"teams":{"nodes":[{"id":"T_design"}]}`, ""},
		{"neither set", `"repositories":{"nodes":[]},"teams":{"nodes":[]}`,
			`"not_applied":[{"argument":"team","result":"not_set","tool":"github.projects.link-team"},` +
				`{"argument":"repository","result":"not_set","tool":"github.projects.link"}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeGitHub{}
			f.failure = func(w http.ResponseWriter, r *http.Request) bool {
				switch document := f.recorded()[len(f.recorded())-1].document; {
				case strings.Contains(document, "team(slug:$team){id}"):
					fmt.Fprint(w, `{"data":{"owner":{"id":"O_octo-org","team":{"id":"T_design"}}}}`)
				case strings.HasPrefix(document, "query($repoOwner"):
					fmt.Fprint(w, `{"data":{"repository":{"id":"R_example"}}}`)
				case strings.Contains(document, "createProjectV2("):
					fmt.Fprintf(w, `{"data":{"create":{"projectV2":{"number":12,"title":"x","closed":false,`+
						`"public":false,%s}}}}`, tt.linked)
				default:
					return false
				}
				return true
			}
			red := &redact.Redactor{}
			core := application.New(registry(t), teamCreateConfig(serve(t, f)), resolver(red, nil), red)
			result, err := invoke(t, core, projectsCreate.ID, "team",
				`{"title":"x","repository":"octo-org/example","team":"design"}`, true)
			if err != nil || !strings.Contains(string(result), `"number":12`) ||
				!strings.Contains(string(result), tt.want) || (tt.want == "") == strings.Contains(string(result), "not_applied") {
				t.Fatalf("result = %s, %v", result, err)
			}
			queries, mutations, _ := split(f.recorded())
			if len(queries) != 2 || len(mutations) != 1 || mutations[0].variables["repository"] != "R_example" ||
				mutations[0].variables["team"] != "T_design" ||
				!strings.Contains(mutations[0].document, "repositoryId:$repository") ||
				!strings.Contains(mutations[0].document, "teamId:$team") {
				t.Errorf("queries = %d, mutations = %+v", len(queries), mutations)
			}
		})
	}
}

// Assignees of a new draft are resolved first; one GitHub does not assign leaves the create incomplete.
func TestProjectDraftCreateWithAssignees(t *testing.T) {
	for _, tt := range []struct{ name, assigned, want string }{
		{"assigned", `{"id":"U_octocat"}`, `"complete":true`},
		{"dropped", ``, "did not assign octocat"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeGitHub{}
			f.failure = func(w http.ResponseWriter, r *http.Request) bool {
				if !strings.Contains(f.recorded()[len(f.recorded())-1].document, "addProjectV2DraftIssue(") {
					return false
				}
				fmt.Fprintf(w, `{"data":{"add":{"projectItem":{"id":"PVTI_new","content":{"assignees":{"nodes":[%s]}}}}}}`,
					tt.assigned)
				return true
			}
			core := viewsCore(t, f, nil)
			result, err := invoke(t, core, draftsCreate.ID, "views", `{"title":"x","assignees":["octocat"]}`, true)
			if err != nil || !strings.Contains(string(result), tt.want) {
				t.Fatalf("result = %s, %v; want %s", result, err, tt.want)
			}
			_, mutations, _ := split(f.recorded())
			if len(mutations) != 1 || fmt.Sprint(mutations[0].variables["assignees"]) != "[U_octocat]" {
				t.Errorf("mutations = %+v", mutations)
			}
		})
	}
}

// A view with grouping, columns, or sorting is one REST create with the numeric field identifiers.
func TestProjectViewCreateArranged(t *testing.T) {
	const arguments = `{"name":"Sprint","layout":"board","fields":["Priority"],"filter":"is:open",` +
		`"group_by":["Priority"],"column_by":["status"],"sort_by":[{"field":"Priority","direction":"desc"}]}`
	const sent = `{"filter":"is:open","group_by":[12],"layout":"board","name":"Sprint","sort_by":[[12,"desc"]],` +
		`"vertical_group_by":[11],"visible_fields":[12]}`
	for _, tt := range []struct{ name, scope, grouped, path, want string }{
		{"organization", "orgs", "[12]", "/api/v3/orgs/octo-org/projectsV2/7/views", `"complete":true`},
		{"user", "users", "[12]", "/api/v3/users/4711/projectsV2/3/views", `"complete":true`},
		{"grouping dropped", "orgs", "[]", "/api/v3/orgs/octo-org/projectsV2/7/views", "did not set group_by;"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeGitHub{}
			f.failure = func(w http.ResponseWriter, r *http.Request) bool {
				last := f.recorded()[len(f.recorded())-1]
				switch {
				case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/views"):
					w.WriteHeader(http.StatusCreated)
					_, _ = io.WriteString(w, `{"id":900,"node_id":"V_new","number":4,"name":"Sprint","layout":"board",`+
						`"filter":"is:open","visible_fields":[12],"group_by":`+tt.grouped+`,"vertical_group_by":[11],`+
						`"sort_by":[[12,"desc"]]}`)
				case strings.Contains(last.document, "{databaseId}"):
					fmt.Fprint(w, `{"data":{"owner":{"databaseId":4711}}}`)
				case strings.Contains(last.document, "fields(first:100)"):
					fmt.Fprintf(w, `{"data":{"owner":{"projectV2":{"id":%q,"fields":{"nodes":[`+
						`{"id":"F_status","databaseId":11,"name":"Status","dataType":"SINGLE_SELECT"},`+
						`{"id":"F_prio","databaseId":12,"name":"Priority","dataType":"SINGLE_SELECT"}]}}}}}`, projectID)
				default:
					return false
				}
				return true
			}
			core := viewsCore(t, f, nil)
			connection := "admin"
			if tt.scope == "users" {
				connection = "user"
			}
			result, err := invoke(t, core, viewsCreate.ID, connection, arguments, true)
			if err != nil || !strings.Contains(string(result), tt.want) ||
				!strings.Contains(string(result), `"column_by":["Status"]`) ||
				!strings.Contains(string(result), `"sort_by":[{"direction":"desc","field":"Priority"}]`) {
				t.Fatalf("result = %s, %v; want %s", result, err, tt.want)
			}
			_, mutations, rest := split(f.recorded())
			last := f.recorded()[len(f.recorded())-1]
			body, _ := json.Marshal(last.body)
			if len(mutations) != 0 || rest[http.MethodPost] != 1 || last.path != tt.path || string(body) != sent {
				t.Errorf("mutations = %d, REST = %v, path = %s, body = %s", len(mutations), rest, last.path, body)
			}
		})
	}
}

// Values the new arguments cannot take end before a secret is read and before GitHub is contacted.
func TestProjectCreateDetailRefusalsBeforeIO(t *testing.T) {
	f := &fakeGitHub{}
	base := serve(t, f)
	reads := 0
	red := &redact.Redactor{}
	lifecycle := application.New(registry(t), teamCreateConfig(base), resolver(red, &reads), red)
	views := application.New(registry(t), viewsConfig(base), resolver(red, &reads), red)

	for _, tt := range []struct {
		core                                   *application.Core
		operation, connection, arguments, want string
	}{
		{lifecycle, projectsCreate.ID, "admin", `{"title":"x","repository":"octo-org/other"}`,
			"repository is outside the targets"},
		{lifecycle, projectsCreate.ID, "admin", `{"title":"x","repository":"R_kgDOA"}`, "repository"},
		{lifecycle, projectsCreate.ID, "team-open", `{"owner":"users/octocat","title":"x","team":"design"}`,
			"teams belong to an organization"},
		{lifecycle, projectsCreate.ID, "team", `{"title":"x","team":"a/b"}`, "team"},
		{lifecycle, projectsCreate.ID, "admin", `{"title":"x","team":"design"}`, "github.projects.link-team"},
		{views, draftsCreate.ID, "views", `{"title":"x","assignees":["not a login"]}`, "assignees"},
		{views, viewsCreate.ID, "views", `{"name":"x","layout":"table","column_by":["Status"]}`, "column_by"},
		{views, viewsCreate.ID, "views", `{"name":"x","layout":"board","group_by":["Status","Priority"]}`, "group_by"},
		{views, viewsCreate.ID, "views", `{"name":"x","layout":"table","sort_by":[{"field":"Status","direction":"up"}]}`,
			"sort_by"},
	} {
		_, err := invoke(t, tt.core, tt.operation, tt.connection, tt.arguments, true)
		var invalid *provider.InvalidRequestError
		if !errors.As(err, &invalid) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s %s = %T %v, want %q", tt.operation, tt.arguments, err, err, tt.want)
		}
	}
	if reads != 0 || len(f.recorded()) != 0 {
		t.Errorf("secret reads = %d, requests = %d; want none", reads, len(f.recorded()))
	}
}
