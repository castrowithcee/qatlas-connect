package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The screen behind the picker takes no click: a click beside its frame acts as esc, on a changed form too, and
// reaches no tab.
func TestAClickBesideThePickerActsAsEscAndReachesNoTab(t *testing.T) {
	open := func(typed bool) *Model {
		m, _, _ := newModel(t)
		m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
		openTickRow(t, m, typed, numberedConnections(5)...)
		press(t, m, "enter", "down")
		if !valuePickerOpen(m) {
			t.Fatalf("screen %v, want the picker", m.screen)
		}
		return m
	}
	for _, typed := range []bool{false, true} {
		m := open(typed)
		before := m.formState()
		clickOn(t, m, "6 Settings")
		if m.screen != screenForm || m.modal != nil || m.section != sectionServices || m.formState() != before {
			t.Errorf("typed %v: screen %v section %v ticks %v, want the form unchanged without the picker", typed,
				m.screen, m.section, rowTicks(m))
		}
	}
}
