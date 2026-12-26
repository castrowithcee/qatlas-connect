package makeapi

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Make tool IDs.
var currentToolIDs = []string{
	"make.connection-access.list",
	"make.connection-access.set",
	"make.connections.create",
	"make.connections.delete",
	"make.connections.editable-schema",
	"make.connections.get",
	"make.connections.list",
	"make.connections.rename",
	"make.connections.set-data",
	"make.connections.test",
	"make.credential-requests.create",
	"make.credential-requests.delete",
	"make.credential-requests.get",
	"make.credential-requests.list",
	"make.data-store-records.create",
	"make.data-store-records.delete",
	"make.data-store-records.list",
	"make.data-store-records.replace",
	"make.data-store-records.update",
	"make.data-stores.create",
	"make.data-stores.delete",
	"make.data-stores.get",
	"make.data-stores.list",
	"make.data-stores.update",
	"make.data-structures.get",
	"make.data-structures.list",
	"make.hook-queue.delete",
	"make.hook-queue.get",
	"make.hook-queue.list",
	"make.hook-queue.stats",
	"make.hooks.delete",
	"make.hooks.disable",
	"make.hooks.enable",
	"make.hooks.get",
	"make.hooks.list",
	"make.hooks.logs",
	"make.hooks.ping",
	"make.hooks.rename",
	"make.hooks.url",
	"make.organization-variables.create",
	"make.organization-variables.delete",
	"make.organization-variables.list",
	"make.organization-variables.update",
	"make.organization.get",
	"make.organization.members",
	"make.organization.payments",
	"make.organization.subscription",
	"make.organization.update",
	"make.organization.usage",
	"make.runs.get",
	"make.runs.list",
	"make.scenario-folders.create",
	"make.scenario-folders.delete",
	"make.scenario-folders.list",
	"make.scenario-folders.update",
	"make.scenarios.blueprint",
	"make.scenarios.create",
	"make.scenarios.get",
	"make.scenarios.list",
	"make.scenarios.run",
	"make.scenarios.start",
	"make.scenarios.stop",
	"make.scenarios.update",
	"make.team-variables.create",
	"make.team-variables.delete",
	"make.team-variables.list",
	"make.team-variables.update",
	"make.team.get",
	"make.team.members",
	"make.team.usage",
	"make.teams.create",
	"make.teams.delete",
	"make.teams.list",
	"make.teams.update",
}

func TestRegistryHoldsExactlyTheCurrentToolIDs(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range reg.All() {
		got = append(got, d.ID)
	}
	sort.Strings(got)
	want := append([]string(nil), currentToolIDs...)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 74 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
