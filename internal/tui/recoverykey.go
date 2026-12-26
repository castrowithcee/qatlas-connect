// The recovery key of the vault: made right after a first passphrase or from the Vault page, and shown once.
package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// recoveryView is the open view of a new recovery key, whatever screen is under it. It holds the only copy of
// the key, which goes with the answer. Nothing but the answer closes it.
type recoveryView struct {
	// key is empty where none could be made; problem is why then.
	key     string
	problem string
	// earlier says that the vault still has the key a new one was to replace.
	earlier bool
	// next runs after the answer, nil for nothing.
	next func() tea.Cmd
}

// recoveryKeyMsg carries the outcome of makeRecoveryKey back into the event loop.
type recoveryKeyMsg struct {
	key    string
	notice string
	err    error
	made   func() tea.Cmd
	next   func() tea.Cmd
}

// makeRecoveryKey makes a new recovery key with the passphrase of the vault, as a command, and shows it. made
// runs as soon as that ended, next once the person answered the view; both run without a key too, since the
// vault is fine without one, and either may be nil.
func (m *Model) makeRecoveryKey(passphrase string, made, next func() tea.Cmd) tea.Cmd {
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyRecoveryKey)
	svc := m.svc
	return func() tea.Msg {
		key, notice, err := svc.NewRecoveryKey(context.Background(), passphrase)
		return recoveryKeyMsg{key: key, notice: notice, err: err, made: made, next: next}
	}
}

func (msg recoveryKeyMsg) apply(m *Model) tea.Cmd {
	m.endVaultWrite()
	// A ctrl+c pressed while the key was made does not count for the view.
	m.settleQuit()
	m.recovery = &recoveryView{key: msg.key, next: msg.next}
	if msg.err != nil {
		m.recovery = &recoveryView{problem: msg.err.Error(), earlier: m.hasRecoveryKey(), next: msg.next}
	}
	m.addWarning(msg.notice)
	if msg.made == nil {
		return nil
	}
	return msg.made()
}

// recoveryAsk is the view of the new recovery key, or of why there is none. The key itself is no part of the
// ask, whose text the editor compares and redacts (see dialogOf).
func (m *Model) recoveryAsk() ask {
	if m.recovery.key == "" {
		question, note := tRecoveryFailed, tRecoveryFailedNote
		if m.recovery.earlier {
			question, note = tRecoveryNotReplaced, tRecoveryNotReplacedNote
		}
		return ask{title: tRecoveryTitle, question: tr(question), notice: true, settle: actEnter,
			details: []kittui.DialogLine{{Text: tr(note)}, {Text: m.recovery.problem, Style: kittui.StyleHint}},
			answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} continue")}}}
	}
	return ask{title: tRecoveryTitle, question: tr(tRecoveryWrite), notice: true, settle: actYes, recoveryKey: true,
		details: []kittui.DialogLine{{}, {Text: tr(tRecoveryNote)}},
		answers: []kittui.Answer{{Action: actYes, Label: hintLabelID("{yes} written down")}}}
}

// answerRecovery drops the key and goes on. The view has one answer; esc is none.
func (m *Model) answerRecovery(act action) tea.Cmd {
	if act == actBack {
		return nil
	}
	next := m.recovery.next
	m.recovery = nil
	if next == nil {
		return nil
	}
	// A warning that came while the view covered it stays for the screen next opens.
	warning := m.warning
	cmd := next()
	if m.warning == "" {
		m.warning = warning
	}
	return cmd
}
