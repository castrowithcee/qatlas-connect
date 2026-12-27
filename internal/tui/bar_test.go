package tui

import (
	"slices"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// button is a button as a person sees it, with the action its click target runs and the key of that action,
// which the button itself does not show.
type button struct {
	kit.Target
	key, label string
}

// buttonsIn are the buttons targets draw on view: those of an action, each with the text of its cells.
func buttonsIn(view string, targets []kit.Target, focus kit.InputFocus) []button {
	lines := strings.Split(ansi.Strip(view), "\n")
	var out []button
	for _, t := range targets {
		if t.Action == "" || t.Rect.Y >= len(lines) {
			continue
		}
		key, _ := keymap.Labels(focus).KeyLabel(t.Action)
		if key == "" {
			key = keyLabel(t.Action)
		}
		label := strings.Trim(ansi.Cut(lines[t.Rect.Y], t.Rect.X, t.Rect.X+t.Rect.Width), " >!")
		out = append(out, button{t, key, label})
	}
	return out
}

// buttonText names buttons as "key label" side by side, in the order they stand.
func buttonText(buttons []button) string {
	texts := make([]string, len(buttons))
	for i, b := range buttons {
		texts[i] = b.key + " " + b.label
	}
	return strings.Join(texts, "  ")
}

// barButtons are the buttons of the action bar of the current screen, as the kit draws them.
func barButtons(m *Model) []button {
	m.layoutWorkspace()
	view, targets := m.kitFrame().Render(styles.Styles, m.spec)
	return buttonsIn(view, slices.DeleteFunc(targets, func(t kit.Target) bool { return t.Rect.Y != m.top-1 }), m.spec.Input)
}

// hasButton reports whether the action bar of the current screen has a button of a with label.
func hasButton(m *Model, a action, label string) bool {
	return slices.ContainsFunc(barButtons(m), func(b button) bool { return b.Action == a && b.label == label })
}

// answers are the buttons of the open modal, without its close sign, its key hints and the entries of a list: the
// kit gives the buttons of a list an item of their own.
func answers(m *Model) []button {
	view := m.render()
	return slices.DeleteFunc(buttonsIn(view, m.modalTargets, m.actionFocus()), func(b button) bool {
		return b.label == "×" || b.label == "" || b.label == b.key || b.Action == actCommand || b.Action == actHelp ||
			b.Zone == kit.ZoneRows && !strings.HasPrefix(b.Item, "\x00B")
	})
}

// dialogButtons names the answers of the open modal as "key label".
func dialogButtons(m *Model) string { return buttonText(answers(m)) }

// answersWith reports whether an answer of the open modal reads label, which a narrow terminal cuts at its end.
func answersWith(m *Model, label string) bool {
	return slices.ContainsFunc(answers(m), func(b button) bool {
		head, cut := strings.CutSuffix(b.label, "…")
		return b.label == label || cut && strings.HasPrefix(label, head)
	})
}

// rowOf is the first of rows from the one at from that holds needle; -1 for none.
func rowOf(rows []string, needle string, from int) int {
	from = max(from, 0)
	if i := slices.IndexFunc(rows[from:], func(row string) bool { return strings.Contains(row, needle) }); i >= 0 {
		return from + i
	}
	return -1
}

// answerRow is the row with the button of the open modal that reads as text, "key label"; -1 for none.
func answerRow(m *Model, text string) int {
	for _, b := range answers(m) {
		if strings.Contains(b.key+" "+b.label, text) {
			return b.Rect.Y
		}
	}
	return -1
}

// The rare actions that reach far are no button: only the action overview names them, with their key.
func TestRareActionsStandInTheActionOverviewAlone(t *testing.T) {
	for _, c := range rareScreens(t) {
		if slices.ContainsFunc(barButtons(c.m), func(b button) bool { return b.Action == c.act }) {
			t.Errorf("%s: %s is a button of the action bar: %s", c.name, c.act, buttonText(barButtons(c.m)))
		}
		if !slices.ContainsFunc(c.m.screenActionRows(c.m.actionHints()), func(r kit.ActionOverviewRow) bool { return r.Action == c.act }) {
			t.Errorf("%s: the action overview does not list %s", c.name, c.act)
		}
	}
}

type rareScreen struct {
	name string
	m    *Model
	act  action
}

func rareScreens(t *testing.T) []rareScreen {
	store, dir, v := newTokenFixture(t)
	fixtureToken(t, v, "ci-valid", nil, "personal")
	token := openApprovalModel(t, store, dir)
	sizedModel(token, 160, 40)
	openTokensUnlocked(t, token)
	token.tokenDetail, token.screen = "ci-valid", screenConfirm

	f := newLogFixture(t)
	f.append("cli", "", "op.one", "wiki", "success")
	logs := sizedModel(f.model(true, f.localToday()), 160, 40)
	return []rareScreen{{"token detail", token, actReveal}, {"logs", logs, actSessions}}
}

// modalKeyName is the key that acts as the button of a in an open modal. ? opens nothing over some of them, while f9
// opens the help over every one.
func modalKeyName(t *testing.T, a action) string {
	if a == actHelp {
		return firstKey(t, actHelpF9)
	}
	return firstKey(t, a)
}

// clickButton clicks the button that runs a: of the open modal, else of the action bar or the save bar.
func clickButton(t *testing.T, m *Model, a action) {
	t.Helper()
	view := m.render()
	targets := slices.Concat(m.frameKeys, m.listTargets)
	if m.modal != nil {
		targets = m.modalTargets
	}
	for _, b := range buttonsIn(view, targets, m.actionFocus()) {
		if b.Action == a && b.label != "" && b.label != "×" {
			clickAt(t, m, b.Rect.X+1, b.Rect.Y)
			return
		}
	}
	t.Fatalf("no button runs %s:\n%s", a, ansi.Strip(view))
}
