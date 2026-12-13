package github

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const statusSetArguments = `{"deployment_id":42,"state":"success"}`

func deploymentStatusConfig(base string) *config.Config {
	cfg := coreConfig(base)
	all := []config.Effect{config.EffectRead, config.EffectCreate}
	tools := []string{deploymentStatusesCreate.ID}
	cfg.Connections["repo"] = config.Connection{Service: "gh", Credential: "gh-reader", Target: repoTarget, Effects: all}
	cfg.Connections["listed"] = config.Connection{Service: "gh", Credential: "gh-reader", Target: repoTarget,
		Effects: all, Tools: tools}
	cfg.Connections["foreign"] = config.Connection{Service: "gh", Credential: "gh-reader",
		Target: "repos/octo-org/other", Effects: all, Tools: tools}
	cfg.Connections["ex"] = config.Connection{Service: "gh", Credential: "gh-reader", Effects: all, Tools: tools,
		Exclude: []string{repoTarget}}
	return cfg
}

func deploymentStatusCore(t *testing.T, status int, response string) (*deploymentWrites, *application.Core) {
	t.Helper()
	w, base := serveDeploymentWrites(t, status, response)
	red := &redact.Redactor{}
	return w, application.New(registry(t), deploymentStatusConfig(base), resolver(red, nil), red)
}

// The proof read comes first, the body carries only the arguments given and never the deprecated target_url,
// and the answer is the status in the shape of github.deployment-statuses.get.
func TestDeploymentStatusCreateReadsTheDeploymentThenSendsOnePost(t *testing.T) {
	d := &fakeDeployments{}
	w, core := deploymentStatusCore(t, http.StatusCreated, d.statusJSON(42, 99))
	if _, err := invoke(t, core, deploymentStatusesCreate.ID, "listed", statusSetArguments, false); err == nil ||
		len(w.d.requests()) != 0 {
		t.Fatalf("create without confirmation = %v, want confirmation-required before GitHub", err)
	}
	arguments := `{"deployment_id":42,"state":"in_progress","description":"Rolling out","environment":"staging",` +
		`"environment_url":"https://staging.example.com","log_url":"https://example.com/run/1","auto_inactive":false}`
	result, err := invoke(t, core, deploymentStatusesCreate.ID, "listed", arguments, true)
	if err != nil {
		t.Fatal(err)
	}
	sent := w.d.requests()
	if len(sent) != 2 || sent[0] != "GET "+deploymentsRoute+"/42" || sent[1] != "POST "+deploymentsRoute+"/42/statuses" {
		t.Fatalf("requests = %v, want one proof read and one POST", sent)
	}
	body := w.bodies()[0]
	if len(body) != 6 || body["state"] != "in_progress" || body["auto_inactive"] != false {
		t.Errorf("body = %v, want the six given members", body)
	}
	if _, ok := body["target_url"]; ok {
		t.Error("body carries target_url")
	}
	descriptor, _, _ := registry(t).Lookup(deploymentStatusesCreate.ID)
	assertDocumentedMembers(t, result, descriptor.OutputSchema, []string{"id", "node_id", "state", "creator",
		"description", "environment", "created_at", "updated_at", "performed_via_github_app", "links"})

	if _, err := invoke(t, core, deploymentStatusesCreate.ID, "listed", statusSetArguments, true); err != nil {
		t.Fatal(err)
	}
	if minimal := w.bodies()[1]; len(minimal) != 1 || minimal["state"] != "success" {
		t.Errorf("minimal body = %v, want only state", minimal)
	}
}

// A deployment another repository owns, another id, or none ends at the proof read without a POST.
func TestDeploymentStatusCreateSendsNoPostForAForeignOrMissingDeployment(t *testing.T) {
	for name, mutate := range map[string]func(*fakeDeployments){
		"another repository": func(d *fakeDeployments) { d.foreignRepository = "https://ghe.example/api/v3/repos/octo-org/other" },
		"another id":         func(d *fakeDeployments) { d.shiftID = 1 },
		"missing": func(d *fakeDeployments) {
			d.fail = func(rw http.ResponseWriter, r *http.Request) bool {
				if r.Method == http.MethodGet {
					return notFoundAnswer(rw)
				}
				return false
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, base := serveDeploymentWrites(t, http.StatusCreated, "{}")
			fail := w.d.fail
			mutate(w.d)
			if w.d.fail == nil {
				w.d.fail = fail
			}
			red := &redact.Redactor{}
			core := application.New(registry(t), deploymentStatusConfig(base), resolver(red, nil), red)
			_, err := invoke(t, core, deploymentStatusesCreate.ID, "listed", statusSetArguments, true)
			if err == nil || (classOf(err) != provider.ClassInvalidResponse && classOf(err) != provider.ClassNotFound) ||
				len(w.posts()) != 0 {
				t.Errorf("create = %v after %d POST requests, want a refusal and none", err, len(w.posts()))
			}
		})
	}
}

// Each refusal names its cause without GitHub's text.
func TestDeploymentStatusCreateNamesTheCauseWithoutProviderText(t *testing.T) {
	for name, tt := range map[string]struct {
		status   int
		class    provider.Class
		fragment string
	}{
		"without permission": {http.StatusForbidden, provider.ClassPermission, "Deployments: read and write"},
		"rejected":           {http.StatusUnprocessableEntity, provider.ClassProviderError, "an argument may be invalid"},
		"rate limited":       {http.StatusTooManyRequests, provider.ClassRateLimited, "rate-limited"},
	} {
		t.Run(name, func(t *testing.T) {
			_, core := deploymentStatusCore(t, tt.status, `{"message":"`+providerCanary+`"}`)
			_, err := invoke(t, core, deploymentStatusesCreate.ID, "listed", statusSetArguments, true)
			if classOf(err) != tt.class || err == nil || !strings.Contains(err.Error(), tt.fragment) ||
				strings.Contains(err.Error(), providerCanary) || strings.Contains(err.Error(), uncertain) {
				t.Errorf("%s = %v, want %s naming %q without provider text", name, err, tt.class, tt.fragment)
			}
		})
	}
}

// An unclear outcome, including a created status that cannot be shown, leaves the POST sent exactly once.
func TestDeploymentStatusCreateIsNeverRepeatedAfterAnUnclearOutcome(t *testing.T) {
	for name, answer := range map[string]func(http.ResponseWriter, *http.Request){
		"server error": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
		"dropped connection": func(w http.ResponseWriter, _ *http.Request) {
			if connection, _, err := w.(http.Hijacker).Hijack(); err == nil {
				connection.Close()
			}
		},
		"answer without an id": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"state":"success"}`))
		},
		"client timeout": nil,
	} {
		t.Run(name, func(t *testing.T) {
			_, d, base := serveDeployments(t)
			stall := newChangeStall(t)
			if answer == nil {
				answer = stall.answer
			}
			d.fail = func(w http.ResponseWriter, r *http.Request) bool {
				if r.Method != http.MethodPost {
					return false
				}
				d.mu.Unlock()
				defer d.mu.Lock()
				answer(w, r)
				return true
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if name == "client timeout" {
				ctx, cancel = stall.context()
			}
			defer cancel()
			_, err := client(t, base, repoTarget).createDeploymentStatus(ctx,
				&deploymentStatusArguments{DeploymentID: 42, State: "success"})
			if err == nil || !strings.Contains(err.Error(), "may have been applied") {
				t.Errorf("create = %v, want an unclear outcome", err)
			}
			sent := 0
			for _, request := range d.requests() {
				if strings.HasPrefix(request, http.MethodPost+" ") {
					sent++
				}
			}
			if sent != 1 {
				t.Errorf("sent %d POST requests, want exactly one", sent)
			}
		})
	}
}

// A repository outside the targets, an excluded one, a connection without the tool in its list, and
// arguments out of bounds are refused before a secret is read or GitHub is contacted.
func TestDeploymentStatusCreateRefusesBadRequestsBeforeIO(t *testing.T) {
	w, base := serveDeploymentWrites(t, http.StatusCreated, "{}")
	reads := 0
	red := &redact.Redactor{}
	reg := registry(t)
	core := application.New(reg, deploymentStatusConfig(base), resolver(red, &reads), red)
	refused := func(connection, arguments string) {
		t.Helper()
		reads = 0
		before := len(w.d.requests())
		if _, err := invoke(t, core, deploymentStatusesCreate.ID, connection, arguments, true); err == nil {
			t.Errorf("%s %s succeeded, want a refusal", connection, arguments)
		}
		if reads != 0 || len(w.d.requests()) != before {
			t.Errorf("%s %s reached the credential or GitHub", connection, arguments)
		}
	}
	refused("foreign", `{"repository":"octo-org/example","deployment_id":42,"state":"success"}`)
	refused("ex", `{"repository":"octo-org/example","deployment_id":42,"state":"success"}`)
	refused("repo", statusSetArguments)
	long := strings.Repeat("a", 2050)
	for _, argument := range []string{`{"state":"success"}`, `{"deployment_id":42}`, `{"deployment_id":0,"state":"success"}`,
		`{"deployment_id":42,"state":"done"}`, `{"deployment_id":42,"state":"success","target_url":"https://example.com"}`,
		`{"deployment_id":42,"state":"success","description":"` + strings.Repeat("d", 141) + `"}`,
		`{"deployment_id":42,"state":"success","description":"a\u0001"}`,
		`{"deployment_id":42,"state":"success","environment":""}`,
		`{"deployment_id":42,"state":"success","environment":"` + strings.Repeat("e", 256) + `"}`,
		`{"deployment_id":42,"state":"success","log_url":"ftp://example.com/x"}`,
		`{"deployment_id":42,"state":"success","log_url":""}`,
		`{"deployment_id":42,"state":"success","environment_url":"https://example.com/` + long + `"}`,
		`{"deployment_id":42,"state":"success","environment_url":"not an address"}`,
		`{"deployment_id":42,"state":"success","auto_inactive":"yes"}`} {
		refused("listed", argument)
	}
	descriptor, _, _ := reg.Lookup(deploymentStatusesCreate.ID)
	if !descriptor.RequiresToolAllowList || descriptor.Risk.Confirmation != capability.ConfirmationRequired {
		t.Error("github.deployment-statuses.create is not listed-only with confirmation")
	}
	for _, argument := range descriptor.Arguments {
		if argument.Name == "target_url" {
			t.Error("github.deployment-statuses.create offers target_url")
		}
	}
	var schema map[string]any
	if err := json.Unmarshal(descriptor.InputSchema, &schema); err != nil || schema["additionalProperties"] != false {
		t.Errorf("input schema = %s, want closed", descriptor.InputSchema)
	}
}
