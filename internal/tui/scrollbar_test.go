package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// dragBar presses the first cell of the scroll bar among targets, drags it to the last one and releases it there.
func dragBar(t *testing.T, m *Model, targets []kittui.Target) {
	t.Helper()
	for _, target := range targets {
		if target.Item != scrollBarItem {
			continue
		}
		x, top, end := target.Rect.X, target.Rect.Y, target.Rect.Y+target.Rect.Height-1
		for _, msg := range []tea.MouseMsg{
			tea.MouseClickMsg{X: x, Y: top, Button: tea.MouseLeft},
			tea.MouseMotionMsg{X: x, Y: end, Button: tea.MouseLeft},
			tea.MouseReleaseMsg{X: x, Y: end, Button: tea.MouseLeft},
		} {
			_, cmd := m.Update(msg)
			m.render()
			deliver(m, cmd)
		}
		return
	}
	t.Fatalf("no scroll bar among the targets:\n%s", screenOf(m))
}

// A scroll bar drags what it stands beside to its end, over the screen as in it, and opens or marks nothing else.
func TestDraggingAScrollBarScrolls(t *testing.T) {
	m := sizedModel(groupModel(t), 100, 28)
	m.openHelp()
	m.render()
	dragBar(t, m, m.modalTargets)
	if at, atEnd := helpScroll(t, m); at == 0 || !atEnd {
		t.Errorf("the help stands at line %d, at its end %v", at, atEnd)
	}

	m = sizedModel(groupModel(t), 80, 18)
	openEntryForm(t, m, sectionConnections, "wiki-docs")
	m.render()
	focus, state, before := m.focus, m.formState(), m.render()
	dragBar(t, m, m.listTargets)
	if m.render() == before || m.formState() != state || m.screen != screenForm {
		t.Errorf("dragging the bar of a form from row %d: row %d, screen %v:\n%s", focus, m.focus, m.screen, m.render())
	}
}
