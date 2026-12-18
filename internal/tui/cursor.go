package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// cursorMark is a zero-width escape sequence that inputView leaves in the cell where the terminal cursor
// belongs. Every layer that places a field (prefixes, panels, dialogs, the dimmed backdrop) keeps or drops it
// like any escape sequence, so the position found in the finished frame is the drawn one with no offset of
// its own to keep in step.
const cursorMark = "\x1b_qatlas-cursor\x1b\\"

// takeCursor removes the cursor marks from frame and returns the cell of the first one, or nil without a mark.
func takeCursor(frame string) (string, *tea.Cursor) {
	if !strings.Contains(frame, cursorMark) {
		return frame, nil
	}
	var found *tea.Cursor
	for y, line := range strings.Split(frame, "\n") {
		if before, _, ok := strings.Cut(line, cursorMark); ok {
			found = tea.NewCursor(ansi.StringWidth(before), y)
			found.Blink = false
			break
		}
	}
	return strings.ReplaceAll(frame, cursorMark, ""), found
}
