package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// tickForm is a kit form in a terminal width cells wide with the focus on a row whose values enter opens to
// tick: the service form with a row like the models of a token.
func tickForm(t *testing.T, width int) *Model {
	t.Helper()
	m := kitServiceForm(t, width, 40)
	m.fields = append(m.fields, field{label: vorbilderLabel, kind: fieldToolList,
		choices: []string{"default", "read", "create"}, selected: map[string]bool{}})
	m.keepPristine()
	focusField(t, m, vorbilderLabel)
	return m
}

// Cancel, esc and a click beside the frame leave the row and the whole form as they were, and a click beside
// the frame reaches nothing of the screen behind it.
func TestEveryWayOutOfThePickerLeavesTheRow(t *testing.T) {
	for _, way := range []string{"cancel", "esc", "beside"} {
		m := tickForm(t, 100)
		press(t, m, "enter")
		before, focus := m.formState(), m.focus
		press(t, m, "down")
		m.render()
		switch way {
		case "cancel":
			clickButton(t, m, actBack)
		case "esc":
			press(t, m, "esc")
		case "beside":
			clickAt(t, m, 0, m.termHeight/2)
		}
		if m.modal != nil || m.valuePick != nil || m.screen != screenForm {
			t.Fatalf("%s left the picker open on screen %v", way, m.screen)
		}
		if m.formState() != before || m.focus != focus || m.section != sectionServices {
			t.Errorf("%s changed the form: ticks %v focus %d section %v", way, rowTicks(m), m.focus, m.section)
		}
	}
}

// The picker always takes the search, so ctrl+c neither quits nor drops the changed ticks there; esc asks about them.
func TestCtrlCKeepsTheChangedTicksOfThePicker(t *testing.T) {
	m := tickForm(t, 100)
	press(t, m, "enter")
	typeText(t, m, "create")
	press(t, m, " ")
	pump(t, m, "ctrl+c")
	if m.quitting || !valuePickerOpen(m) || !m.pickerMarks["create"] {
		t.Fatalf("ctrl+c on changed ticks: quitting %v screen %v ticks %v", m.quitting, m.screen, m.pickerMarks)
	}
	press(t, m, "esc", "esc")
	if view := screenOf(m); m.screen != screenLeave || !strings.Contains(view, "the ticks changed") {
		t.Fatalf("esc on changed ticks: screen %v\n%s", m.screen, view)
	}
	if m.modal == nil || m.modal != kittui.Modal(m.question) || len(m.modalsUnder) != 0 || m.baseScreen() != screenForm {
		t.Fatalf("the question is not the one dialog over the form: base %v", m.baseScreen())
	}
	press(t, m, "esc")
	if !valuePickerOpen(m) || !m.pickerMarks["create"] {
		t.Fatalf("keeping on editing left screen %v with the ticks %v", m.screen, m.pickerMarks)
	}
}

// Space ticks while a search is typed, unless a value holds a space: that value must stay searchable, so
// space then types.
func TestSpaceTicksWhileTypingOnlyWhereNoValueHoldsASpace(t *testing.T) {
	for _, spaced := range []bool{false, true} {
		m := tickForm(t, 100)
		if spaced {
			m.fields[m.focus].choices = append(m.fields[m.focus].choices, "two words")
		}
		press(t, m, "enter")
		typeText(t, m, "crea")
		press(t, m, "space")
		query, ticked := m.valuePick.list.Query(), m.pickerMarks["create"]
		if spaced && (query != "crea " || ticked) || !spaced && (query != "crea" || !ticked) {
			t.Errorf("a value with a space %v: space left the search %q and the tick %v", spaced, query, ticked)
		}
	}
}

// A value is drawn through the log filter: a control character never reaches the terminal.
func TestAValueWithAControlCharacterIsDrawnHarmless(t *testing.T) {
	m := tickForm(t, 100)
	m.fields[m.focus].choices = append(m.fields[m.focus].choices, "evil\x1b]52;c;eA==\x07\x1b[2Jname")
	press(t, m, "enter")
	if !valuePickerOpen(m) {
		t.Fatalf("the picker did not open: %q", m.fail)
	}
	view := m.render()
	if strings.Contains(view, "\x1b]52") || strings.Contains(view, "\x07") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("the control characters of a value reach the terminal:\n%q", view)
	}
	if !strings.Contains(ansi.Strip(view), "evil�]52;c;eA==��[2Jname") {
		t.Errorf("the value is not drawn with its control characters replaced:\n%s", ansi.Strip(view))
	}
}

// The picker stands over the form where it fits and fills the workspace where it does not, at every size the
// editor supports, with the marked value and its keys on screen.
func TestTheValuePickerFitsEverySize(t *testing.T) {
	for _, size := range [][2]int{{minimumWidth, minimumHeight}, {59, 19}, {80, 24}, {150, 42}} {
		m, _, _ := newModel(t)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		openTickRow(t, m, true, numberedConnections(60)...)
		press(t, m, "enter")
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := screenOf(m)
		assertViewFits(t, m.render(), size[0], size[1])
		if !valuePickerOpen(m) || !strings.Contains(view, "> [ ] conn-000") || !strings.Contains(view, "esc cancel") ||
			strings.Contains(view, "Resize terminal") {
			t.Errorf("the picker at %dx%d:\n%s", size[0], size[1], view)
		}
	}
}

// The info key explains the marked value over the picker, which comes back when the explanation closes; the
// letter stays text of the search, so only the extra info key does so there.
func TestTheInfoKeyExplainsTheMarkedValueOverThePicker(t *testing.T) {
	keepKeys(t)
	applyKeys(map[action]string{actInfo: "f3"})
	m := tickForm(t, 100)
	// A row named after a term, so each of its values has an explanation.
	m.fields[m.focus].label = "service"
	press(t, m, "enter")
	press(t, m, "i")
	if infoOpen(m) || m.valuePick.list.Query() != "i" {
		t.Fatalf("the info letter is no search text: explanation %v search %q", infoOpen(m), m.valuePick.list.Query())
	}
	press(t, m, "backspace", "f3")
	if !infoOpen(m) {
		t.Fatalf("the extra info key opened nothing:\n%s", m.render())
	}
	press(t, m, "esc")
	if infoOpen(m) || !valuePickerOpen(m) {
		t.Fatalf("closing the explanation left explanation %v and screen %v, want the picker", infoOpen(m), m.screen)
	}
}
