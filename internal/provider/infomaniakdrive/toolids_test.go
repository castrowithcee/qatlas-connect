package infomaniakdrive

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of kDrive tool IDs.
var currentToolIDs = []string{
	"infomaniak.drive.access.get",
	"infomaniak.drive.access.grant",
	"infomaniak.drive.access.revoke",
	"infomaniak.drive.access.update",
	"infomaniak.drive.drives.list",
	"infomaniak.drive.dropbox.delete",
	"infomaniak.drive.dropbox.get",
	"infomaniak.drive.files.copy",
	"infomaniak.drive.files.download",
	"infomaniak.drive.files.get",
	"infomaniak.drive.files.list",
	"infomaniak.drive.files.move",
	"infomaniak.drive.files.rename",
	"infomaniak.drive.files.replace",
	"infomaniak.drive.files.stat",
	"infomaniak.drive.files.trash",
	"infomaniak.drive.files.upload",
	"infomaniak.drive.folders.create",
	"infomaniak.drive.links.delete",
	"infomaniak.drive.links.get",
	"infomaniak.drive.links.list",
	"infomaniak.drive.trash.delete",
	"infomaniak.drive.trash.empty",
	"infomaniak.drive.trash.list",
	"infomaniak.drive.trash.restore",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 25 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
