package github

import (
	"sort"
	"strings"
	"testing"
)

func TestRegistryHoldsExactlyTheCurrentToolIDs(t *testing.T) {
	reg := registryOf(t)
	var got []string
	for _, d := range reg.All() {
		got = append(got, d.ID)
	}
	sort.Strings(got)
	want := expectedToolIDs(allExpectedTools)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("registry holds %d tools, differing from the expected %d IDs", len(got), len(want))
	}
}
