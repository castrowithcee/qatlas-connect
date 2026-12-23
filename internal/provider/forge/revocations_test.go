package forge

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// revocations are the tools that take access away.
var revocations = []*tool{collaboratorsRemove, teamMembersRemove, teamRepositoriesRemove, repositoryTeamsRemove,
	orgMembersRemove}

// rightsTools are the tools that give or take access, offered only where a tools list names them.
var rightsTools = append(slices.Clone(revocations), collaboratorsAdd, teamMembersAdd,
	teamsCreate, teamsUpdate, teamRepositoriesAdd, repositoryTeamsAdd)

func revoking(p *product, c config.Connection) config.Connection {
	c.Tools = nil
	for _, t := range rightsTools {
		c.Tools = append(c.Tools, p.toolID(t))
	}
	return c
}

// via is the connection that offers tl with the boundaries of name.
func via(tl *tool, name string) string {
	if slices.Contains(rightsTools, tl) {
		return name + "-revoke"
	}
	return name
}

// addRevokeConnections adds "<name>-revoke" for every connection: the same boundaries, naming the listed-only
// rights tools.
func addRevokeConnections(p *product, cfg *config.Config) *config.Config {
	for name, c := range maps.Clone(cfg.Connections) {
		cfg.Connections[name+"-revoke"] = revoking(p, c)
	}
	return cfg
}

func TestAccessRemovalIsNotOfferedByReadAndUpdate(t *testing.T) {
	reg := registry(t)
	for _, p := range products {
		cfg := testConfig(p)
		cfg.Connections["change"] = config.Connection{Service: "forge", Credential: "token",
			Effects: []config.Effect{config.EffectRead, config.EffectUpdate}, Targets: []string{"orgs/acme"}}
		red := &redact.Redactor{}
		reads := 0
		core := application.New(reg, cfg, resolver(red, &reads), red)
		arguments := map[*tool]string{
			collaboratorsRemove:    `{"repository":"acme/widget","collaborator":"alice"}`,
			teamMembersRemove:      `{"id":7,"username":"octo"}`,
			teamRepositoriesRemove: `{"id":7,"repository":"acme/widget"}`,
			repositoryTeamsRemove:  `{"repository":"acme/widget","team":"developers"}`,
			orgMembersRemove:       `{"organization":"acme","username":"octo"}`,
		}
		for _, tl := range revocations {
			d, _, ok := reg.Lookup(p.toolID(tl))
			if !ok || d.Version != 2 || d.Risk.Effect != capability.EffectDelete || !d.RequiresToolAllowList ||
				d.Risk.Confirmation != capability.ConfirmationRequired {
				t.Errorf("%s descriptor = %+v", p.toolID(tl), d)
			}
			e := &environment{core: core, red: red, reads: &reads, calls: &[]call{}, p: p}
			if _, err := e.invoke(t, tl, "change", arguments[tl]); err == nil || !strings.Contains(err.Error(), "effect-not-permitted") || reads != 0 {
				t.Errorf("%s offered to read and update: %v", p.toolID(tl), err)
			}
		}
	}
}
