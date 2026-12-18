package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/tuidocs"
)

// openHelp opens the help page of the screen shown, over it and over any modal that stands there: the page of
// the most specific screen ID that has one, else the first page. The screen under the help keeps its input, its
// focus and its choice, and a masked input stays in its dialog. The page ends with the line to the action
// overview, which lists the keys of the screen.
func (m *Model) openHelp() {
	h, err := kittui.NewHelp(kittui.HelpSpec{
		Pages: tuidocs.FS, Lang: uiLang,
		Keys: kittui.HelpKeys{Left: actLeft, Right: actRight, Next: actTopicNext, Prev: actTopicPrev,
			Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actHome, Last: actEnd,
			Back: actBack, Help: actHelp, Outline: actOutline, Enter: actEnter, Search: actSearch},
		Note:         kittui.TextID(tMacFnNote),
		CloseOutside: true,
	}, keymap, translator(infoExtraLabel() != "" && !m.infoReachable()))
	if err != nil {
		m.fail = err.Error()
		return
	}
	h.OpenScreen(m.helpScreens()...)
	m.showModal(h, func(act action) tea.Cmd {
		m.closeModal()
		if act == actBack || act == actHelp {
			return nil
		}
		// Over a modal only the action overview opens, as its own key does there; any other key is the modal's.
		if m.modal != nil && (act != actActions || !m.modalLeavesActions()) {
			return nil
		}
		// A line of the key list runs as its key does on the screen.
		return m.pressAction(act)
	})
}
