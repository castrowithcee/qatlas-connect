package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// boundView cuts plain text to the workspace.
func (m *Model) boundView(view string) string { return m.boundTo(view, m.width, m.height) }

// boundTo cuts view to width by height. Lines that already fit keep their styling; only a line that does
// not fit is cut, which the callers keep to plain text.
func (m *Model) boundTo(view string, width, height int) string {
	width, height = max(width, 1), max(height, 1)
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i := range lines {
		if lipgloss.Width(lines[i]) > width {
			lines[i] = clipCells(lines[i], width)
		}
	}
	return strings.Join(lines, "\n")
}

// truncateLeft keeps the end of text within width and marks the cut at its start.
func truncateLeft(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	if width <= 1 {
		return clipCells("…", max(width, 0))
	}
	runes := []rune(text)
	for i := range runes {
		if tail := string(runes[i:]); lipgloss.Width(tail) <= width-1 {
			return "…" + tail
		}
	}
	return "…"
}

// clipCells cuts text to width visible cells. Escape sequences count no cells and are never split; when
// the cut leaves a style open, a reset ends it. Text without escapes stays a true prefix of its input.
func clipCells(text string, width int) string {
	if width <= 0 {
		return ""
	}
	var b strings.Builder
	state := byte(ansi.NormalState)
	used, styled := 0, false
	for rest := text; rest != ""; {
		// No parser: only the bounds and widths of the sequences count, and a parser allocates a 64 KiB
		// buffer per call.
		seq, w, n, next := ansi.DecodeSequence(rest, state, nil)
		state = next
		if w == 0 && ansi.HasCsiPrefix(seq) && strings.HasSuffix(seq, "m") {
			// An SGR sequence: keep it whole; a bare reset leaves nothing open.
			b.WriteString(seq)
			styled = seq != "\x1b[m" && seq != "\x1b[0m"
		} else if w == 0 && strings.HasPrefix(seq, "\x1b") {
			b.WriteString(seq)
		} else {
			if used+w > width {
				if styled {
					b.WriteString("\x1b[m")
				}
				return b.String()
			}
			b.WriteString(seq)
			used += w
		}
		rest = rest[n:]
	}
	return b.String()
}

func truncateCells(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	if width <= 0 {
		return ""
	}
	if width == 1 {
		return "…"
	}
	return clipCells(text, width-1) + "…"
}

func wrapCells(text string, width int) string {
	if width <= 0 {
		return ""
	}
	var lines []string
	for text != "" {
		line := clipCells(text, width)
		if line == "" {
			break
		}
		lines = append(lines, line)
		text = strings.TrimPrefix(text, line)
	}
	return strings.Join(lines, "\n")
}

func padLine(text string, width int) string {
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

// wrapped fits a message into the terminal instead of leaving it to be cut off at the right edge.
//
// The messages of the cascade carry the way out at their end: the file to chmod, the command to run, the
// variable to export. A truncated line loses exactly the part the reader needs, and it is the longest
// messages, the ones that explain the most, that get truncated. Wrapping keeps all of it on screen and
// needs nothing but the width the terminal already reports.
func (m *Model) wrapped(style lipgloss.Style, text string) string {
	return render(style, m.usable(0), text)
}

// render wraps text into width and styles it line by line. A line that fits is left exactly as it is,
// including a trailing blank that may be the cursor of an input. A line that does not is wrapped, and its
// pieces lose their trailing blanks: Lip Gloss pads them and keeps the space at a wrap point, which can make
// a piece one cell wider than asked for and push the frame out of line.
func render(style lipgloss.Style, width int, text string) string {
	width = max(width, 1)
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if lipgloss.Width(line) <= width {
			out = append(out, style.Render(line))
			continue
		}
		for _, piece := range strings.Split(lipgloss.NewStyle().Width(width).Render(line), "\n") {
			out = append(out, style.Render(strings.TrimRight(piece, " ")))
		}
	}
	return strings.Join(out, "\n")
}

// usable is the room left for text after a prefix of n cells.
//
// A terminal that has not reported its width yet is assumed to be the usual one; a terminal that reported a
// width narrower than the prefix still gets one cell to wrap into, rather than being drawn at the assumed
// width and spilling. Falling back to the assumed width because the real one is small would be the very
// truncation this is here to avoid.
func (m *Model) usable(prefix int) int {
	width := m.width
	if width <= 0 {
		width = defaultWidth
	}
	if width-prefix < 1 {
		return 1
	}
	return width - prefix
}

// fit returns the prefix to draw and the room left for the text beside it, so that the two together never
// exceed the terminal. A terminal narrower than the prefix keeps one cell for the text and loses part of
// the prefix: an indent that pushes text past the right edge is worse than a missing indent.
func (m *Model) fit(prefix string) (string, int) { return m.fitIn(m.usable(0), prefix) }

// fitIn is fit within the first room cells of the workspace.
func (m *Model) fitIn(room int, prefix string) (string, int) {
	if m.width > 0 {
		if room := room - 1; room < len(prefix) {
			prefix = prefix[:max(room, 0)]
		}
	}
	return prefix, max(room-len(prefix), 1)
}

// hintIndent is where the hint and the warnings under a row start.
const hintIndent = "    "

// indented draws a hint under the row it belongs to and keeps its continuation lines there too, so a hint
// that needs two lines still reads as one hint rather than as a stray sentence at the left margin.
func (m *Model) indented(text string) string {
	return m.indentedWith(styles.hint, text)
}

func (m *Model) indentedWith(style lipgloss.Style, text string) string {
	indent, width := m.fit(hintIndent)
	lines := strings.Split(render(style, width, text), "\n")
	for i, l := range lines {
		lines[i] = indent + l
	}
	return strings.Join(lines, "\n")
}

// The words an empty row shows. The word itself carries the meaning, so the dimming is never the only
// signal (NO_COLOR keeps the word): none is a list or choice with nothing in it, any a list whose being
// empty puts no limit on the connection, required a list that must not stay empty.
const (
	wordNone     = "none"
	wordAny      = "any"
	wordRequired = "required"
)

// emptyValue draws the empty value of a row of any kind the same way.
func emptyValue(word string) string { return styles.hint.Render(wordText(word)) }

// shownLabel is the text a row label is drawn as, in the language of the editor. Every label of a form
// passes through here, for its width as well as for its text, so the label column fits the drawn label.
func (m *Model) shownLabel(label string) string { return labelText(label) }

// minLabelColumn is the narrowest cap the label column is cut to in a narrow terminal.
const minLabelColumn = 12

// row draws one line of a list. A line that does not fit is continued under its own entry instead of being
// cut off at the right edge: the list is where the source of every secret role stands, and that is the part
// that falls off first.
func (m *Model) row(active bool, text string) string { return m.rowIn(m.usable(0), active, text) }

// rowIn is row within the first room cells of the workspace.
func (m *Model) rowIn(room int, active bool, text string) string {
	blank, width := m.fitIn(room, "  ")
	marker := blank
	if active && len(blank) == 2 {
		marker = "> "
	}
	style := lipgloss.NewStyle()
	if active {
		style = styles.active
	}
	lines := strings.Split(render(style, width, text), "\n")
	for i, l := range lines {
		prefix := blank
		if i == 0 {
			prefix = marker
		}
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}

// listRowIn draws one row of a table within the first room cells of the workspace. text is already cut to fit
// beside the marker: long cells are shortened before they ever reach here, never wrapped. The marked row is
// highlighted the full width of the row, behind a narrow accent mark, which is '>' where colour cannot show
// the bar, so NO_COLOR or an ASCII terminal still shows which one it is; every other row is plain.
func (m *Model) listRowIn(room int, active bool, text string) string {
	blank, width := m.fitIn(room, "  ")
	if !active {
		return blank + padLine(text, width)
	}
	body := padLine(text, width)
	if len(blank) != 2 {
		// No room for the mark: the bar alone shows the row.
		return styles.activeRow.Render(keepStyle(blank+body, styles.activeRow))
	}
	// The cells of the text may reset their own styles, so the bar is set again after each reset.
	return styles.selMark.Render(selectionMark()) + styles.activeRow.Render(keepStyle(" "+body, styles.activeRow))
}

// selectionMark leads the marked row: a narrow accent bar where colour shows it, and '>' where it does not,
// so the selection never depends on colour alone.
func selectionMark() string {
	// The plain terminal palette has colour but no selection fill for the bar to stand on.
	if noColour() || styles.Palette().Selection == "" {
		return ">"
	}
	return "▌"
}

// hint is the key line of a screen. Like every other prose line it is wrapped into the terminal instead of
// being cut off at its right edge.
func (m *Model) hint(text string) string { return "\n" + m.wrapped(styles.hint, text) }

// withCopyKeyShown adds the copy group to a key line of the footer where the screen has something to copy.
func (m *Model) withCopyKeyShown(text string) string {
	if m.copyKeyShown() {
		return withCopyKey(text)
	}
	return text
}

// withInfoKey names the info key in front of the command key where the screen has an explanation to show.
func (m *Model) withInfoKey(text string) string {
	if strings.Contains(text, "{command} cmds") && !strings.Contains(text, "{info}") && m.infoWorks() {
		return strings.Replace(text, "{command} cmds", "{info} info · {command} cmds", 1)
	}
	return text
}
