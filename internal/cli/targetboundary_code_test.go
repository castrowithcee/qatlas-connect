package cli

import "regexp"

var forgeBoundaryTargets = []string{"repos/boundary/allowed", "orgs/boundary"}

var boundaryForge = &boundaryProvider{
	answers: []boundaryAnswer{replyTo(`GET \S+/api/v1/version( |$)`, `{"version":"1.26.0"}`),
		replyTo(`GET \S+/api/v1/teams/(\d+)( |$)`, `{"id":$1,"name":"Example","organization":{"id":1,"username":"outside",`+
			`"name":"outside"}}`),
		replyTo(`GET \S+/notifications/threads/(\d+)`, `{"id":$1,"repository":{"id":1,"name":"other",`+
			`"full_name":"outside/other",`+
			`"owner":{"login":"outside"}},"subject":{"title":"Example"}}`),
	},
	fix: map[string]string{
		"forgejo.admin-unadopted.adopt":  `{"owner":"outside"}`,
		"forgejo.admin-unadopted.delete": `{"owner":"outside"}`,
		"gitea.admin-unadopted.adopt":    `{"owner":"outside"}`,
		"gitea.admin-unadopted.delete":   `{"owner":"outside"}`,
	},
	cases: []boundaryCase{
		{name: "repository", targets: forgeBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set: map[string]any{"repository": "outside/other"}, drop: []string{"owner", "organization"}},
		{name: "owner", targets: forgeBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set: map[string]any{"owner": "orgs/outside", "organization": "outside"}, drop: []string{"repository"},
			fill: map[string]any{"issue_repository": "outside/other"},
			skip: []string{"forgejo.repositories.fork", "gitea.repositories.fork"}},
		{name: "destination", targets: forgeBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			fill: map[string]any{"repository": "boundary/allowed", "organization": "outside"},
			only: []string{"forgejo.repositories.fork", "gitea.repositories.fork"}},
		{name: "own account", targets: []string{"repos/boundary/allowed"}, drop: []string{"organization"},
			fill: map[string]any{"repository": "boundary/allowed"}, only: []string{"forgejo.repositories.create",
				"forgejo.repositories.fork", "gitea.repositories.create", "gitea.repositories.fork"}},
		{name: "account", targets: forgeBoundaryTargets, marks: []string{"boundary"},
			without: []string{"repository", "owner", "organization"}},
		{name: "default repository", watch: true, targets: []string{"repos/boundary/allowed"},
			marks: []string{"boundary"}, drop: []string{"repository", "owner", "organization"}},
		{name: "default owner", watch: true, targets: []string{"orgs/boundary"},
			marks: []string{"boundary"}, drop: []string{"repository", "owner", "organization"}},
	}}

var githubBoundaryTargets = []string{"repos/boundary/allowed", "orgs/boundary", "users/boundary",
	"orgs/boundary/projects/990001", "users/octocat", "registry-hosts/registry.example.com"}

var githubBoundaryControl = []string{"repos/outside/other", "orgs/outside", "orgs/octo-archive", "users/octocat",
	"orgs/outside/projects/7", "registry-hosts/registry.example.com"}

// githubNamedAccounts are the tools that need more than their place among the targets: the account they
// invite, the owner they hand over to, or the host they register.
var githubNamedAccounts = []string{"github.collaborators.add", "github.organization-invitations.create",
	"github.private-registries.create", "github.repositories.transfer", "github.team-members.invite"}

var boundaryGitHub = &boundaryProvider{reads: regexp.MustCompile(`"query":"\s*query`),
	answers: []boundaryAnswer{replyTo(`GET \S+/notifications/threads/(\d+)`,
		`{"id":"$1","repository":{"full_name":"outside/other"},"subject":{"title":"Example","type":"Issue"}}`),
		replyTo(`GET \S+/user( |$)`, `{"login":"outside","id":1,"type":"User"}`)},
	fix: map[string]string{
		"github.code-security-configurations.attach": `{"selected_repositories":["outside/other"]}`,
		"github.code-security-configurations.detach": `{"selected_repositories":["outside/other"]}`,
		"github.private-registries.create":           `{"selected_repositories":["outside/other"]}`,
		"github.repositories.delete":                 `{"confirm_name":"outside/other"}`,
		"github.repositories.transfer":               `{"confirm_name":"outside/other"}`,
	},
	cases: []boundaryCase{
		{name: "repository", targets: githubBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set:  map[string]any{"repository": "outside/other"},
			fill: map[string]any{"owner": "orgs/outside", "project": "orgs/outside/projects/7"},
			drop: []string{"organization"}, skip: githubNamedAccounts},
		{name: "owner", targets: githubBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set: map[string]any{"owner": "orgs/outside"}, drop: []string{"repository"},
			skip: append([]string{"github.team-repositories."}, githubNamedAccounts...)},
		{name: "organization", targets: githubBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set: map[string]any{"organization": "orgs/outside"},
			fill: map[string]any{"visibility": "all",
				"definitions": []any{map[string]any{"property_name": "team", "value_type": "string"}}},
			drop: []string{"repository", "environment", "use_default", "properties"},
			skip: []string{"github.repositories.fork"}},
		{name: "destination", targets: githubBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			fill: map[string]any{"repository": "boundary/allowed", "organization": "orgs/outside"},
			only: []string{"github.repositories.fork"}},
		{name: "own account", targets: []string{"repos/boundary/allowed"}, drop: []string{"organization", "owner"},
			fill: map[string]any{"repository": "boundary/allowed"},
			only: []string{"github.repositories.create", "github.repositories.fork"}},
		{name: "project", targets: githubBoundaryTargets, marks: []string{"boundary"}, outside: []string{"outside"},
			set: map[string]any{"project": "orgs/outside/projects/7"}},
		{name: "named account", targets: githubBoundaryTargets, control: githubBoundaryControl,
			marks: []string{"boundary"}, outside: []string{"outside"},
			fill: map[string]any{"repository": "outside/other", "owner": "orgs/outside"}, only: githubNamedAccounts},
		{name: "account", targets: githubBoundaryTargets, marks: []string{"boundary"},
			without: []string{"repository", "owner", "organization", "project"}},
		{name: "default repository", watch: true, targets: []string{"repos/boundary/allowed"},
			marks: []string{"boundary"}, drop: []string{"repository", "owner", "organization", "project"}},
		{name: "default owner", watch: true, targets: []string{"orgs/boundary"},
			marks: []string{"boundary"}, drop: []string{"repository", "owner", "organization", "project"}},
	}}

var boundaryN8n = &boundaryProvider{
	answers: []boundaryAnswer{
		replyTo(`GET \S+/data-tables/(\w+)( |$)`, `{"id":"$1","name":"Orders","projectId":"VmwOO9HeTEj20kxM",`+
			`"columns":[{"id":"wxyz1234abcd5678","name":"email","type":"string"},`+
			`{"id":"wxyz1234abcd5679","name":"status","type":"string"}]}`),
		replyTo(`GET \S+/executions/(\d+)`, `{"id":$1,"workflowId":"outsideWorkflow","status":"error"}`),
		replyTo(`GET \S+/workflows/(\w+)`, `{"id":"$1","name":"Other","shared":[{"projectId":"VmwOO9HeTEj20kxM",`+
			`"project":{"id":"VmwOO9HeTEj20kxM"}}]}`),
		replyTo(`GET \S+/variables`, `{"data":[{"id":"abcd1234efgh5678","key":"API_BASE","value":"x",`+
			`"project":{"id":"VmwOO9HeTEj20kxM"}}]}`),
		replyTo(`GET \S+/credentials`, `{"data":[{"id":"R2DjclaysHbqn778","name":"Reporting","type":"httpBasicAuth",`+
			`"shared":[{"id":"VmwOO9HeTEj20kxM","role":"credential:owner"}]}]}`),
	},
	cases: []boundaryCase{
		{name: "workflow", targets: []string{"workflow/boundaryAllowed"}, marks: []string{"boundaryAllowed"}},
		{name: "project", targets: []string{"project/boundaryAllowed"}, control: []string{"project/VmwOO9HeTEj20kxM"},
			marks: []string{"boundaryAllowed"}, fill: map[string]any{"project_id": "VmwOO9HeTEj20kxM"}},
	}}

var boundaryMake = &boundaryProvider{baseURL: "https://eu1.make.com",
	answers: []boundaryAnswer{
		replyTo(`GET \S+/data-stores/(\d+)`, `{"dataStore":{"id":$1,"name":"Orders","teamId":1}}`),
		replyTo(`GET \S+/data-structures/(\d+)`, `{"dataStructure":{"id":$1,"name":"Order","teamId":1}}`),
		replyTo(`GET \S+/connections/(\d+)`, `{"connection":{"id":$1,"name":"Shop","teamId":1,"organizationId":1}}`),
		replyTo(`GET \S+/hooks/(\d+)`, `{"hook":{"id":$1,"name":"Orders","teamId":1}}`),
		replyTo(`GET \S+/scenarios/(\d+)`, `{"scenario":{"id":$1,"name":"Orders","teamId":1}}`),
		replyTo(`GET \S+/requests/([^/? ]+)`, `{"request":{"id":"$1","teamId":1,"organizationId":1}}`),
		replyTo(`GET \S+/teams/(\d+)`, `{"team":{"id":$1,"name":"Customer","organizationId":1}}`),
	},
	cases: []boundaryCase{
		{name: "team", targets: []string{"team/990001"}, control: []string{"team/1"}, marks: []string{"990001"}},
		{name: "organization", targets: []string{"organization/990002"}, control: []string{"organization/1"},
			marks: []string{"990002"}},
	}}
