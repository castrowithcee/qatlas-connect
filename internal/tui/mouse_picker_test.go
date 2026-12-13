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
		seedConnections(t, m, numberedConnections(5)...)
		m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
		if typed {
			openDefaultForm(t, m)
		} else {
			openSectionByName(t, m, sectionDefaults)
			press(t, m, "n")
			focusField(t, m, "connection")
		}
		press(t, m, "/", "down")
		if !valuePickerOpen(m) {
			t.Fatalf("screen %v, want the picker", m.screen)
		}
		return m
	}
	for _, typed := range []bool{false, true} {
		m := open(typed)
		value := m.fieldValue("connection")
		clickOn(t, m, "6 Settings")
		if m.screen != screenForm || m.modal != nil || m.section != sectionDefaults || m.fieldValue("connection") != value {
			t.Errorf("typed %v: screen %v section %v value %q, want the form unchanged without the picker", typed,
				m.screen, m.section, m.fieldValue("connection"))
		}
	}
}
