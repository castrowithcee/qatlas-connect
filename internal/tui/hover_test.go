package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

func TestHoverHighlightsAButtonAndAMotionDoesNothingElse(t *testing.T) {
	before, saved := profile, styles
	t.Cleanup(func() { setProfile(before); setTheme(saved) })
	setProfile(kittui.ProfileTrueColor)
	applyTheme(kittui.ThemeTerminal)
	m := sizedModel(groupModel(t), 100, 40)
	openSectionByName(t, m, sectionServices)
	m.fail = "a message that stays"
	plain := m.View().Content
	var x, y int
	for _, b := range buttonsIn(m.render(), m.frameKeys, m.actionFocus()) {
		if b.label != "" {
			x, y = b.Rect.X+1, b.Rect.Y
			break
		}
	}
	screen, section, cursor, fail := m.screen, m.section, listCursor(m), m.fail

	_, cmd := m.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseNone})
	hovered := m.View().Content
	if cmd != nil {
		t.Error("a bare motion returned a command")
	}
	if hovered == plain {
		t.Errorf("no highlight at %d,%d", x, y)
	}
	if ansi.Strip(hovered) != ansi.Strip(plain) {
		t.Error("the highlight changed the text of the screen")
	}
	if m.screen != screen || m.section != section || listCursor(m) != cursor || m.fail != fail {
		t.Error("a bare motion changed the state")
	}
	if m.adminSessionActive() {
		t.Error("a bare motion started an admin session")
	}

	m.prefs.MouseEnabled = false
	off := m.render()
	m.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseNone})
	if m.View().Content != off {
		t.Error("a highlight with the mouse off")
	}
}
