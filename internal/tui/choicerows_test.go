package tui

import (
	"slices"
	"strings"
	"testing"
)

// takeChoice takes the value at index at of the focused choice row from its list.
func takeChoice(t *testing.T, m *Model, at int) {
	t.Helper()
	from, key := m.fields[m.focus].index, "down"
	if at == from {
		return
	}
	if at < from {
		from, at, key = at, from, "up"
	}
	press(t, m, append(append([]string{"enter"}, slices.Repeat([]string{key}, at-from)...), "enter")...)
}

// stepChoice takes the value by places further in the list of the focused choice row, round its ends.
func stepChoice(t *testing.T, m *Model, by int) {
	t.Helper()
	f := m.fields[m.focus]
	takeChoice(t, m, ((f.index+by)%len(f.choices)+len(f.choices))%len(f.choices))
}

// withoutMark is a line of the form without its first cell, which holds the mark of a change in the form of a
// saved entry.
func withoutMark(m *Model, line string) string {
	if m.screen != screenForm || m.formCreates() {
		return line
	}
	return strings.TrimPrefix(strings.Replace(line, "●", " ", 1), " ")
}
