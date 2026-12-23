package excalidrawplus

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Excalidraw+ tool IDs.
var currentToolIDs = []string{
	"excalidraw-plus.collections.delete",
	"excalidraw-plus.collections.list",
	"excalidraw-plus.content.patch",
	"excalidraw-plus.content.replace",
	"excalidraw-plus.logs.list",
	"excalidraw-plus.scenes.content",
	"excalidraw-plus.scenes.create",
	"excalidraw-plus.scenes.delete",
	"excalidraw-plus.scenes.get",
	"excalidraw-plus.scenes.list",
	"excalidraw-plus.scenes.update",
	"excalidraw-plus.users.get",
	"excalidraw-plus.users.list",
	"excalidraw-plus.users.remove",
	"excalidraw-plus.users.update",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 15 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
