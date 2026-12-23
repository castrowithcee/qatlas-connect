package baserow

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var currentToolIDs = []string{
	"baserow.fields.list",
	"baserow.files.get",
	"baserow.files.upload",
	"baserow.rows.batch-create",
	"baserow.rows.batch-delete",
	"baserow.rows.batch-update",
	"baserow.rows.create",
	"baserow.rows.delete",
	"baserow.rows.get",
	"baserow.rows.list",
	"baserow.rows.move",
	"baserow.rows.search",
	"baserow.rows.update",
	"baserow.tables.list",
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
	if strings.Join(got, "\n") != strings.Join(currentToolIDs, "\n") || len(got) != 14 {
		t.Errorf("registry holds %d tools %v, want the %d current IDs", len(got), got, len(currentToolIDs))
	}
}
