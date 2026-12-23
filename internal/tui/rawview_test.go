package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A line longer than a log field is whole in the raw tab, wrapped, and in its copy.
func TestRawViewAndCopyKeepLongLinesWhole(t *testing.T) {
	m := newTableModel(t, 140)
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 50})
	openSectionByName(t, m, sectionConnections)
	name := m.names[0]
	if isGroupRow(name) {
		name = m.names[1]
	}
	selectRow(m, name)
	canary := "canary" + strings.Repeat("z", 12)
	m.redactor.Add(canary)
	long := strings.Repeat("0123456789", 40)
	conn := m.cfg.Connections[name]
	conn.Description = "start\u202e" + canary + long + "end"
	m.cfg.Connections[name] = conn

	showRaw(t, m)
	if drawn := strings.Join(m.rawBody(name, 40), ""); !strings.Contains(ansi.Strip(drawn), long+"end") {
		t.Errorf("the raw tab cuts the line:\n%s", drawn)
	}
	for _, line := range m.rawBody(name, 40) {
		if w := ansi.StringWidth(line); w > 40 {
			t.Errorf("a line is %d cells wide, want at most 40: %q", w, line)
		}
	}
	press(t, m, "pgdown", "pgdown")
	if view := screenOf(m); !strings.Contains(view, "end ") {
		t.Errorf("the pane does not show the end of the line:\n%s", view)
	}
	got, ok := pressCopy(m)
	if !ok || !strings.Contains(got, long+"end") {
		t.Fatalf("the copy cuts the line: %q", got)
	}
	if strings.Contains(got, canary) || strings.Contains(got, "\u202e") {
		t.Errorf("the copy holds a secret or a formatting character: %q", got)
	}
}
