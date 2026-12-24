package manage

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A save that also sets the selection ends what the new selection offers without an end, and EditTemporaryTools
// accepts what is left.
func TestSettledEditsFitTheSelection(t *testing.T) {
	const get, drop = "wiki.pages.get", "wiki.pages.delete"
	soon, past := decisionEpoch.Add(time.Minute), decisionEpoch.Add(-time.Minute)
	own, prefix := temporaryAt(drop, soon), temporaryAt("wiki.pages.*", soon)
	all := []string{"wiki.pages.*"}
	for name, tc := range map[string]struct {
		tools   []string
		entries []config.TemporaryTool
		edits   []TemporaryEdit
		want    []TemporaryEdit
	}{
		"nothing lasting":       {[]string{get}, []config.TemporaryTool{own}, []TemporaryEdit{offerFor(drop, time.Hour)}, []TemporaryEdit{offerFor(drop, time.Hour)}},
		"entry now lasting":     {all, []config.TemporaryTool{own}, nil, []TemporaryEdit{{Tool: drop}}},
		"extended, now lasting": {all, []config.TemporaryTool{own}, []TemporaryEdit{offerFor(drop, time.Hour)}, []TemporaryEdit{{Tool: drop}}},
		"ended, now lasting":    {all, []config.TemporaryTool{own}, []TemporaryEdit{{Tool: drop}}, []TemporaryEdit{{Tool: drop}}},
		"offer now lasting":     {all, nil, []TemporaryEdit{offerFor(drop, time.Hour)}, nil},
		"expired, now lasting":  {all, []config.TemporaryTool{temporaryAt(drop, past)}, []TemporaryEdit{offerFor(drop, time.Hour)}, nil},
		"prefix partly lasting": {[]string{drop}, []config.TemporaryTool{prefix}, nil, nil},
		"prefix all lasting":    {all, []config.TemporaryTool{prefix}, nil, []TemporaryEdit{{Tool: prefix.Tool}}},
		"end of a gone entry":   {[]string{get}, nil, []TemporaryEdit{{Tool: drop}}, nil},
	} {
		cfg := config.New(decisionCatalog{})
		cfg.Services["svc"] = config.Service{Provider: "wiki"}
		cfg.Connections["c"] = config.Connection{Service: "svc", Tools: tc.tools, TemporaryTools: tc.entries}
		got := SettleTemporaryEdits(cfg, "c", decisionEpoch, tc.edits)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
		if err := EditTemporaryTools(cfg, "c", decisionEpoch, got...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTemporaryViewNamesEveryRunningEntry(t *testing.T) {
	soon := decisionEpoch.Add(time.Minute)
	cfg := config.New(decisionCatalog{})
	cfg.Services["svc"] = config.Service{Provider: "wiki"}
	cfg.Connections["c"] = config.Connection{Service: "svc", Tools: []string{"wiki.pages.get"},
		TemporaryTools: []config.TemporaryTool{temporaryAt("wiki.pages.*", soon), temporaryAt("wiki.pages.delete", soon),
			temporaryAt("wiki.gone.get", soon), temporaryAt("wiki.spaces.get", decisionEpoch)}}
	view := TemporaryViewOf(cfg, "c", decisionEpoch)
	for tool, want := range map[string][]string{"wiki.pages.delete": {"wiki.pages.delete", "wiki.pages.*"},
		"wiki.pages.update": {"wiki.pages.*"}, "wiki.gone.get": {"wiki.gone.get"}, "wiki.spaces.get": nil} {
		var got []string
		for _, entry := range view.Entries[tool] {
			got = append(got, entry.Tool)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s runs by %v, want %v", tool, got, want)
		}
	}
	if !view.Lasting["wiki.pages.get"] || view.Lasting["wiki.pages.delete"] {
		t.Errorf("lasting = %v", view.Lasting)
	}
}
