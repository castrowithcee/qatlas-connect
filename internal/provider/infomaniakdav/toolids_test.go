package infomaniakdav

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Infomaniak DAV tool IDs.
var currentToolIDs = []string{
	"infomaniak.dav.address-books.list",
	"infomaniak.dav.calendars.list",
	"infomaniak.dav.contacts.create",
	"infomaniak.dav.contacts.delete",
	"infomaniak.dav.contacts.get",
	"infomaniak.dav.contacts.list",
	"infomaniak.dav.contacts.update",
	"infomaniak.dav.events.create",
	"infomaniak.dav.events.delete",
	"infomaniak.dav.events.get",
	"infomaniak.dav.events.list",
	"infomaniak.dav.events.update",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 12 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
