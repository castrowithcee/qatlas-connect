package twentycrm

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Twenty CRM tool IDs.
var currentToolIDs = []string{
	"twenty-crm.activity-targets.create",
	"twenty-crm.activity-targets.delete",
	"twenty-crm.activity-targets.list",
	"twenty-crm.agents.get",
	"twenty-crm.agents.list",
	"twenty-crm.attachments.get",
	"twenty-crm.attachments.list",
	"twenty-crm.attachments.upload",
	"twenty-crm.companies.create",
	"twenty-crm.companies.delete",
	"twenty-crm.companies.destroy",
	"twenty-crm.companies.get",
	"twenty-crm.companies.list",
	"twenty-crm.companies.restore",
	"twenty-crm.companies.update",
	"twenty-crm.logic-functions.get",
	"twenty-crm.logic-functions.list",
	"twenty-crm.meta-fields.create",
	"twenty-crm.meta-fields.delete",
	"twenty-crm.meta-fields.get",
	"twenty-crm.meta-fields.update",
	"twenty-crm.meta-objects.create",
	"twenty-crm.meta-objects.delete",
	"twenty-crm.meta-objects.get",
	"twenty-crm.meta-objects.list",
	"twenty-crm.meta-objects.update",
	"twenty-crm.objects.get",
	"twenty-crm.objects.list",
	"twenty-crm.page-layouts.get",
	"twenty-crm.page-layouts.list",
	"twenty-crm.page-layout-tabs.create",
	"twenty-crm.page-layout-tabs.delete",
	"twenty-crm.page-layout-widgets.create",
	"twenty-crm.page-layout-widgets.delete",
	"twenty-crm.page-layout-widgets.update",
	"twenty-crm.records.batch-create",
	"twenty-crm.records.batch-delete",
	"twenty-crm.records.batch-update",
	"twenty-crm.records.create",
	"twenty-crm.records.delete",
	"twenty-crm.records.destroy",
	"twenty-crm.records.duplicates",
	"twenty-crm.records.get",
	"twenty-crm.records.group-by",
	"twenty-crm.records.list",
	"twenty-crm.records.merge",
	"twenty-crm.records.merge-preview",
	"twenty-crm.records.restore",
	"twenty-crm.records.search",
	"twenty-crm.records.search-all",
	"twenty-crm.records.update",
	"twenty-crm.roles.create",
	"twenty-crm.roles.delete",
	"twenty-crm.roles.list",
	"twenty-crm.roles.set-field-permissions",
	"twenty-crm.roles.set-object-permissions",
	"twenty-crm.roles.set-permission-flags",
	"twenty-crm.roles.update",
	"twenty-crm.skills.get",
	"twenty-crm.skills.list",
	"twenty-crm.view-fields.create",
	"twenty-crm.view-fields.delete",
	"twenty-crm.view-fields.update",
	"twenty-crm.view-filters.create",
	"twenty-crm.view-filters.delete",
	"twenty-crm.view-filters.update",
	"twenty-crm.view-groups.delete",
	"twenty-crm.view-groups.update",
	"twenty-crm.views.create",
	"twenty-crm.views.delete",
	"twenty-crm.views.get",
	"twenty-crm.views.list",
	"twenty-crm.views.update",
	"twenty-crm.view-sorts.create",
	"twenty-crm.view-sorts.delete",
	"twenty-crm.view-sorts.update",
	"twenty-crm.webhooks.delete",
	"twenty-crm.webhooks.get",
	"twenty-crm.webhooks.list",
	"twenty-crm.webhooks.update",
	"twenty-crm.workflow-runs.list",
	"twenty-crm.workflow-runs.retry",
	"twenty-crm.workflow-runs.stop",
	"twenty-crm.workflows.get",
	"twenty-crm.workflows.list",
	"twenty-crm.workflow-versions.activate",
	"twenty-crm.workflow-versions.deactivate",
	"twenty-crm.workspace-members.get",
	"twenty-crm.workspace-members.list",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 89 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
