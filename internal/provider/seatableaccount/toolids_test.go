package seatableaccount

import (
	"sort"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

var currentToolIDs = []string{
	"seatable.account.snapshots.list",
	"seatable.account.snapshots.restore",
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
	if strings.Join(got, "\n") != strings.Join(currentToolIDs, "\n") {
		t.Errorf("registry holds %v, want %v", got, currentToolIDs)
	}
}
