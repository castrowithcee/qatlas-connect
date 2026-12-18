package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The Activity screen draws its tabs and filters inside the panel of the table, so the focus shows by the
// frame of that panel and by the marked tab or field; nothing outside the panel carries a focus marker, and
// without colour the marker and the double frame still tell where the focus is.
func TestActivityFocusStaysInsideItsPanel(t *testing.T) {
	withNoColor(t)
	t.Setenv("LC_ALL", "en_US.UTF-8")
	for _, size := range []struct{ w, h int }{{minimumWidth, minimumHeight}, {80, 24}, {150, 42}} {
		for _, focus := range []logFocus{logFocusTabs, logFocusBar, logFocusRows} {
			t.Run(fmt.Sprintf("%dx%d/focus %v", size.w, size.h, focus), func(t *testing.T) {
				m := heatModel(t, activityLog(t))
				m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
				m.setLogTab(logTabTable)
				m.logs.setFocus(focus, false)
				view := m.render()
				assertViewFits(t, view, size.w, size.h)
				lines := strings.Split(ansi.Strip(view), "\n")
				framed := m.logs.framed
				marked := 0
				for _, line := range lines[2:] {
					if strings.Contains(line, "> ") {
						marked++
						if framed && !strings.HasPrefix(line, "║ ") && !strings.HasPrefix(line, "│ ") {
							t.Errorf("a focus marker stands outside the panel: %q", line)
						}
					}
				}
				if marked == 0 {
					t.Errorf("nothing carries the focus marker:\n%s", ansi.Strip(view))
				}
				if framed && !strings.Contains(ansi.Strip(view), "╔═") {
					t.Errorf("the panel frame does not show the focus without colour:\n%s", ansi.Strip(view))
				}
			})
		}
	}
}
