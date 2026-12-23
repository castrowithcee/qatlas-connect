package penpot

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Penpot tool IDs.
var currentToolIDs = []string{
	"penpot.comments.create",
	"penpot.comments.delete",
	"penpot.comments.list",
	"penpot.comments.threads",
	"penpot.comments.update",
	"penpot.files.create",
	"penpot.files.delete",
	"penpot.files.export",
	"penpot.files.get",
	"penpot.files.import",
	"penpot.files.list",
	"penpot.files.move",
	"penpot.files.purge",
	"penpot.files.rename",
	"penpot.files.restore",
	"penpot.libraries.link",
	"penpot.libraries.list",
	"penpot.libraries.share",
	"penpot.media.from-url",
	"penpot.media.upload",
	"penpot.members.list",
	"penpot.members.remove",
	"penpot.members.set-role",
	"penpot.projects.create",
	"penpot.projects.delete",
	"penpot.projects.list",
	"penpot.projects.rename",
	"penpot.snapshots.create",
	"penpot.snapshots.restore",
	"penpot.teams.create",
	"penpot.teams.delete",
	"penpot.teams.list",
	"penpot.webhooks.delete",
	"penpot.webhooks.list",
	"penpot.webhooks.update",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 35 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
