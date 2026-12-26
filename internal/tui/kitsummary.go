package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// listRowSummary is the value of a row of a list of tools, targets or paths as the kit form shows it: how many
// entries it holds, or that it holds none.
func (m *Model) listRowSummary(f field) string {
	switch f.kind {
	case fieldToolList:
		return m.toolListSummary(f)
	case fieldTargets:
		if len(f.entries) > 0 {
			return targetsSummary(f.entries, f.excluded)
		}
		if metadata, _ := m.cfg.ProviderMetadata(m.formProvider()); metadata.Target.Required {
			return emptyValue(wordRequired)
		}
		return emptyValue(wordAny)
	case fieldPaths:
		kind, none := "paths", wordAny
		if isFilesLabel(f.label) {
			kind, none = "directories", wordNone
		}
		if len(f.entries) == 0 {
			return emptyValue(none)
		}
		return listSummary(f.entries, kind)
	}
	return f.value()
}

// toolListSummary is the value of a tool list row: the ticked tools of a list kept by name, else how many of
// the offered tools are ticked.
func (m *Model) toolListSummary(f field) string {
	marked := f.marked()
	switch f.label {
	case forwardLabel, vorbilderLabel:
		if len(marked) == 0 {
			return emptyValue(wordNone)
		}
		return strings.Join(marked, ", ")
	case blockedLabel:
		return m.blockedSummary(f)
	case temporaryLabel:
		return m.temporarySummary(f)
	}
	switch {
	case len(marked) == 0:
		return emptyValue(wordNone) + tr(tRenderNoToolIsOffered)
	case f.label != toolListLabel:
		return tr(tRenderOfTicked, len(marked), len(f.choices))
	}
	metadata, _ := m.cfg.ProviderMetadata(m.formProvider())
	value := tr(tRenderOf, len(marked), len(f.choices))
	if covered := m.toolsSelectedCount(m.formProvider(), marked); covered != len(marked) {
		// A prefix is ticked: the entries say little, the tools they cover today are what is selected.
		value = tr(tFormListedPrefix, covered)
	}
	if effects := config.EffectsOfTools(metadata, marked); len(effects) > 0 {
		names := make([]string, len(effects))
		for i, effect := range effects {
			names[i] = string(effect)
		}
		value += " · " + strings.Join(names, ", ")
	}
	return value
}
