package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The open list of a choice row follows its mark, so a person never takes a value unseen: going through the
// list marks every value on screen once, and enter takes the one marked last.
func TestALongChoiceListShowsEveryValueItMarks(t *testing.T) {
	newDefault := func(t *testing.T) *Model {
		m, _, _ := newModel(t)
		var names []string
		for i := range 60 {
			names = append(names, fmt.Sprintf("conn-%03d", i))
		}
		seedConnections(t, m, names...)
		openSectionByName(t, m, sectionDefaults)
		pressNew(t, m)
		return m
	}
	newConnection := func(t *testing.T) *Model {
		m := formsBase(t, navWidth, navHeight)
		openSectionByName(t, m, sectionConnections)
		pressNew(t, m)
		return m
	}
	general := func(t *testing.T) *Model {
		m, _, _ := newModel(t)
		openSectionByName(t, m, sectionGeneral)
		return m
	}
	for _, tc := range []struct {
		label         string
		open          func(t *testing.T) *Model
		width, height int
		atLeast       int
	}{
		{"connection", newDefault, 100, 30, 60},
		{activeForLabel, newConnection, 80, 24, 9},
		{themeLabel, general, 80, 24, 13},
	} {
		t.Run(tc.label, func(t *testing.T) {
			m := tc.open(t)
			focusField(t, m, tc.label)
			sizedModel(m, tc.width, tc.height)
			choices := m.fields[m.focus].choices
			if len(choices) < tc.atLeast {
				t.Fatalf("the row has %d values, want at least %d", len(choices), tc.atLeast)
			}
			takeChoice(t, m, 0)
			press(t, m, "enter")
			for i, choice := range choices {
				if i > 0 {
					press(t, m, "down")
				}
				want := "> " + m.choiceRowText(tc.label, choice)
				if view := ansi.Strip(m.render()); !strings.Contains(view, "║ "+want) {
					t.Fatalf("the marked value %d, %q, is not on screen:\n%s", i, want, view)
				}
			}
			press(t, m, "down", "enter") // the list stops at its last value
			if got, want := m.fields[m.focus].value(), choices[len(choices)-1]; got != want {
				t.Errorf("enter took %q, want the marked %q", got, want)
			}
		})
	}
}
