package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A masked dialog draws the kit's mask for every typed character and its own cursor cell, so the terminal
// cursor stays off.
func TestAMaskedDialogDrawsTheMaskAndNoTerminalCursor(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.openVaultUnlockPrompt(m.screen)
	typeText(t, m, "pä日")
	plain := ansi.Strip(m.render())
	if strings.Contains(plain, "pä") || strings.Contains(plain, "日") || !strings.Contains(plain, masked(3)) {
		t.Errorf("masked field shows the text or lacks three mask cells:\n%s", plain)
	}
	if c := m.View().Cursor; c != nil {
		t.Errorf("the masked dialog sets the terminal cursor at %d,%d", c.X, c.Y)
	}
}

func TestNoCursorWithoutAFocusedField(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for name, show := range map[string]func(){
		"overview": func() { m.screen = screenNav },
		"list":     func() { openSectionByName(t, m, sectionServices) },
		// Every form runs on the kit form, which draws its cursor as a cell of its own.
		"form": func() {
			openSectionByName(t, m, sectionDefaults)
			m.openForm("")
			focusField(t, m, "domain")
		},
	} {
		show()
		if c := m.View().Cursor; c != nil {
			t.Errorf("%s: cursor at %v, want none", name, *c)
		}
	}
}
