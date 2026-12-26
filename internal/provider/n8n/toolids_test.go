package n8n

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of n8n tool IDs.
var currentToolIDs = []string{
	"n8n.audit.generate",
	"n8n.credentials.create",
	"n8n.credentials.delete",
	"n8n.credentials.get",
	"n8n.credentials.list",
	"n8n.credentials.schema",
	"n8n.credentials.test",
	"n8n.credentials.transfer",
	"n8n.credentials.update",
	"n8n.data-columns.add",
	"n8n.data-columns.delete",
	"n8n.data-columns.list",
	"n8n.data-columns.update",
	"n8n.data-rows.delete",
	"n8n.data-rows.insert",
	"n8n.data-rows.list",
	"n8n.data-rows.update",
	"n8n.data-rows.upsert",
	"n8n.data-tables.create",
	"n8n.data-tables.delete",
	"n8n.data-tables.get",
	"n8n.data-tables.list",
	"n8n.data-tables.rename",
	"n8n.executions.get",
	"n8n.executions.list",
	"n8n.executions.retry",
	"n8n.executions.stop",
	"n8n.folders.create",
	"n8n.folders.delete",
	"n8n.folders.get",
	"n8n.folders.list",
	"n8n.folders.update",
	"n8n.project-members.add",
	"n8n.project-members.list",
	"n8n.project-members.remove",
	"n8n.project-members.set-role",
	"n8n.projects.create",
	"n8n.projects.delete",
	"n8n.projects.list",
	"n8n.projects.update",
	"n8n.source-control.pull",
	"n8n.source-control.push",
	"n8n.source-control.status",
	"n8n.tags.create",
	"n8n.tags.delete",
	"n8n.tags.get",
	"n8n.tags.list",
	"n8n.tags.update",
	"n8n.users.delete",
	"n8n.users.get",
	"n8n.users.list",
	"n8n.users.set-role",
	"n8n.variables.create",
	"n8n.variables.delete",
	"n8n.variables.list",
	"n8n.variables.update",
	"n8n.workflows.activate",
	"n8n.workflows.create",
	"n8n.workflows.deactivate",
	"n8n.workflows.get",
	"n8n.workflows.list",
	"n8n.workflows.update",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 62 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
