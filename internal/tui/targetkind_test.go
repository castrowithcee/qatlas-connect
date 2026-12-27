package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// F6 and its button show the next kind of the level; ctrl+y, which puts a change back in every text field, and
// ctrl+t, which terminal multiplexers take, do nothing here.
func TestTheNextKindKeySwitchesTheKind(t *testing.T) {
	reg := capability.NewRegistry()
	err := reg.RegisterProvider(config.ProviderMetadata{
		ID: "lister", Name: "Lister",
		Target: config.TargetMetadata{Label: "target", Multiple: true, Kinds: []config.TargetKind{
			{Name: "group", Forms: []string{"g/NAME"}},
			{Name: "team", Forms: []string{"t/NAME"}},
		}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := pickerModelOn(t, reg, &listSource{list: pickPage(group("a"))})
	openPicker(t, m)
	lv := m.targetPick.top()
	for _, key := range []string{"ctrl+t", "ctrl+y"} {
		pump(t, m, key)
		if lv.kind() != "group" {
			t.Errorf("%s switched the kind to %s", key, lv.kind())
		}
	}
	pump(t, m, "f6")
	if lv.kind() != "team" {
		t.Errorf("F6 left the kind %s, want team", lv.kind())
	}
	if !slices.ContainsFunc(barButtons(m), func(b button) bool { return b.Action == actNextKind }) {
		t.Errorf("the action bar has no button for the next kind: %s", buttonText(barButtons(m)))
	}
}
