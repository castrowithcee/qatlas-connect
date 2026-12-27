package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	actActions   action = kit.ActionActions
	actActionsF4 action = kit.ActionActionsF4
)

// everywhereActions are the actions that act on every screen, as the action overview lists them last.
var everywhereActions = []action{actSave, actHelp, actCommand, actLock, actInfo}

// actionsPressed reports whether the key press opens the action overview: its letter where nothing is typed,
// and a key that types no character, f4 in the standard table, wherever it acts.
func (m *Model) actionsPressed(key tea.KeyPressMsg) bool {
	if m.keyCapture() {
		return false
	}
	return keymap.Is(key, actActions, kit.InputText) || keymap.Is(key, actActionsF4, kit.InputText) ||
		(keyIs(key, actActions) || keyIs(key, actActionsF4)) && !m.typing()
}

// modalPress gives a key press to the open modal, or opens the action overview or the help over it where the key
// is theirs. f9 opens the help over every modal; the screen under it keeps what is typed and chosen.
func (m *Model) modalPress(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.modalOpensActions(msg):
		m.openActions()
	case m.helpF9Pressed(msg) && !m.helpShown():
		m.openHelp()
	default:
		return m.modalKey(msg)
	}
	return nil
}

// modalOpensActions reports whether the key press opens the action overview over the open modal, which names
// the key in its footer too. The help leads to the overview by its own line, and the overview closes on its key.
func (m *Model) modalOpensActions(msg tea.KeyPressMsg) bool {
	focus := m.actionFocus()
	return m.modalLeavesActions() && (keymap.Is(msg, actActions, focus) || keymap.Is(msg, actActionsF4, focus))
}

// actionFocus is the input focus the action overview opens under: that of the open modal, else of the screen.
func (m *Model) actionFocus() kit.InputFocus {
	if m.modal == nil {
		return m.inputFocus()
	}
	if t, ok := m.modal.(interface{ Input() kit.InputFocus }); ok {
		return t.Input()
	}
	return kit.InputNavigation
}

// modalLeavesActions reports whether the open modal leaves the action overview to the application.
func (m *Model) modalLeavesActions() bool {
	switch m.modal.(type) {
	case *kit.Help, *kit.ActionOverview:
		return false
	}
	return true
}

// actionHints are the hints of the key line of the screen, or of the open modal.
func (m *Model) actionHints() []kit.Hint {
	if m.modal != nil {
		return m.modal.Hints()
	}
	return m.keyHints(m.screenKeys)
}

// screenActionRows are the rows of "This screen": the actions of hints, each once, in their order, that act
// under the input focus. What is a button is named as the button is, so its key is found here.
func (m *Model) screenActionRows(hints []kit.Hint) []kit.ActionOverviewRow {
	labels := keymap.Labels(m.actionFocus())
	var rows []kit.ActionOverviewRow
	for _, h := range hints {
		a := h.Action
		// A hint of a screen that acts on its keys before it reads text names them while it types.
		if label, ok := labels.KeyLabel(a); !h.WhileTyping && (!ok || label == "") || a != actSave && slices.Contains(everywhereActions, a) ||
			slices.ContainsFunc(rows, func(r kit.ActionOverviewRow) bool { return r.Action == a }) {
			continue
		}
		if i := slices.IndexFunc(keymap.Actions(), func(e kit.Action) bool { return e.ID == a }); i < 0 || keymap.Actions()[i].SecondWayOf != "" {
			continue
		}
		row := kit.ActionOverviewRow{Action: a}
		if h.Kind != kit.HintNavigation {
			row.Name = h.Label
		}
		rows = append(rows, row)
	}
	return rows
}

// openActions opens the action overview over the current screen: the actions of the screen and those that
// act everywhere, as they are bound now.
func (m *Model) openActions() {
	hints := m.actionHints()
	screen := m.screenActionRows(hints)
	var everywhere []action
	for _, a := range everywhereActions {
		listed := slices.ContainsFunc(screen, func(r kit.ActionOverviewRow) bool { return r.Action == a })
		if label, ok := keymap.Labels(m.actionFocus()).KeyLabel(a); ok && label != "" && !listed {
			everywhere = append(everywhere, a)
		}
	}
	o, err := kit.NewActionOverview(kit.ActionOverviewSpec{
		Keys: kit.ActionOverviewKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown,
			First: actHome, Last: actEnd, Enter: actEnter, Search: actSearch, Back: actBack, Overview: actActions},
		Screen: screen, Everywhere: everywhere, Hints: hints, CloseOutside: true,
	}, keymap, translator(infoExtraLabel() != "" && !m.infoReachable()))
	if err != nil {
		m.fail = err.Error()
		return
	}
	m.clearMessages()
	m.showModal(o, func(act action) tea.Cmd {
		m.closeModal()
		if act == actBack && !o.Chosen() || act == actActions {
			return nil
		}
		// A row runs as its key does on the screen.
		return m.pressAction(act)
	})
}

// openOverlayKey opens the help, the action overview or the command line where the key press asks for one.
func (m *Model) openOverlayKey(msg tea.KeyPressMsg) bool {
	switch {
	case keyIs(msg, actHelp) && m.helpReachable() || m.helpF9Pressed(msg):
		m.openHelp()
	case m.actionsPressed(msg):
		m.openActions()
	case keyIs(msg, actCommand) && m.helpReachable():
		m.openCommandLine()
	default:
		return false
	}
	return true
}
