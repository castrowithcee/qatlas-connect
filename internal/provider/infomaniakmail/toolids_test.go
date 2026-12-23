package infomaniakmail

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// currentToolIDs is the complete set of Infomaniak Mail tool IDs.
var currentToolIDs = []string{
	"infomaniak.mail.attachments.get",
	"infomaniak.mail.drafts.create",
	"infomaniak.mail.drafts.delete",
	"infomaniak.mail.drafts.send",
	"infomaniak.mail.drafts.update",
	"infomaniak.mail.folders.list",
	"infomaniak.mail.messages.delete",
	"infomaniak.mail.messages.expunge",
	"infomaniak.mail.messages.flag",
	"infomaniak.mail.messages.get",
	"infomaniak.mail.messages.list",
	"infomaniak.mail.messages.move",
	"infomaniak.mail.messages.send",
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
	if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 13 {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
