package github

import (
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// With targets, a repository is created or forked under the account behind the token, octocat here, only when
// a user target names that account. Targets without any user are refused before a secret is read.
func TestOwnAccountDestinationMustBeATarget(t *testing.T) {
	f, _, base := serveRepositories(t)
	reads := 0
	red := &redact.Redactor{}
	cfg := repositoriesConfig(base)
	for name, targets := range map[string][]string{
		"orgs":     {"repos/octo-org/*", "orgs/octo-org", "orgs/other-org"},
		"customer": {"repos/octo-org/*", "users/kunde"},
		"own":      {"repos/octo-org/*", "users/OctoCat"},
		"none":     nil,
	} {
		cfg.Connections[name] = config.Connection{Service: "gh", Credential: "gh-reader", Targets: targets,
			Effects: []config.Effect{config.EffectRead, config.EffectCreate}}
	}
	core := application.New(registry(t), cfg, resolver(red, &reads), red)

	for _, call := range []struct{ operation, arguments string }{
		{repositoriesCreate.ID, `{"name":"fresh"}`},
		{repositoriesFork.ID, `{"repository":"octo-org/example"}`},
	} {
		for _, tt := range []struct {
			connection               string
			refused                  bool
			reads, accounts, changes int
		}{
			{"orgs", true, 0, 0, 0},
			{"customer", true, 1, 1, 0},
			{"own", false, 1, 1, 1},
			{"none", false, 1, 0, 1},
		} {
			t.Run(call.operation+" "+tt.connection, func(t *testing.T) {
				reads = 0
				before := len(f.recorded())
				arguments := strings.Replace(call.arguments, "fresh", "fresh-"+tt.connection, 1)
				_, err := invoke(t, core, call.operation, tt.connection, arguments, true)
				if isInvalidRequest(err) != tt.refused || !tt.refused && err != nil {
					t.Errorf("Invoke() = %v, want refused = %t", err, tt.refused)
				}
				accounts, changes := 0, 0
				for _, request := range f.recorded()[before:] {
					switch {
					case request.method != http.MethodGet:
						changes++
					case strings.HasSuffix(request.path, "/user"):
						accounts++
					}
				}
				if reads != tt.reads || accounts != tt.accounts || changes != tt.changes {
					t.Errorf("secret reads, account reads, changes = %d, %d, %d; want %d, %d, %d",
						reads, accounts, changes, tt.reads, tt.accounts, tt.changes)
				}
			})
		}
	}
}
