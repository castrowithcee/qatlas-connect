package seatable

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of SeaTable base tool IDs.
var currentToolIDs = []string{
	"seatable.base.base.operations",
	"seatable.base.collaborators.list",
	"seatable.base.columns.create",
	"seatable.base.columns.delete",
	"seatable.base.columns.list",
	"seatable.base.columns.options-add",
	"seatable.base.columns.options-delete",
	"seatable.base.columns.options-update",
	"seatable.base.columns.update",
	"seatable.base.comments.create",
	"seatable.base.comments.delete",
	"seatable.base.comments.list",
	"seatable.base.files.delete",
	"seatable.base.files.get",
	"seatable.base.files.upload",
	"seatable.base.links.create",
	"seatable.base.links.delete",
	"seatable.base.links.list",
	"seatable.base.links.update",
	"seatable.base.rows.activities",
	"seatable.base.rows.batch-create",
	"seatable.base.rows.batch-delete",
	"seatable.base.rows.batch-update",
	"seatable.base.rows.create",
	"seatable.base.rows.delete",
	"seatable.base.rows.get",
	"seatable.base.rows.list",
	"seatable.base.rows.search",
	"seatable.base.rows.update",
	"seatable.base.snapshots.create",
	"seatable.base.tables.create",
	"seatable.base.tables.delete",
	"seatable.base.tables.duplicate",
	"seatable.base.tables.list",
	"seatable.base.tables.rename",
	"seatable.base.views.create",
	"seatable.base.views.delete",
	"seatable.base.views.get",
	"seatable.base.views.list",
	"seatable.base.views.update",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 40 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
