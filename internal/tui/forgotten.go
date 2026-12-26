// The way out of a forgotten passphrase: every prompt for the passphrase of the vault leads to a new one, which its
// recovery key sets.
package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

type resetStep int

const (
	resetKey resetStep = iota
	resetNew
	resetConfirm
	resetRunning
	// resetDone and resetLeft tell how it ended, with a new passphrase or without.
	resetDone
	resetLeft
)

// passphraseReset is that way while it is open. The prompt it was opened from stays under it and asks again
// afterwards: the recovery key proves no admin. Only this holds the typed key and passphrase, until the last entry
// hands them on.
type passphraseReset struct {
	step resetStep
	key  string
	next string
	// notice is what became of the vault process, which any attempt may have locked, and problem why no other attempt
	// helps or what the new passphrase left undone. Both wait for the end, since a small terminal has no room for them beside an input.
	notice, problem string
}

// passphraseResetMsg carries the outcome of runReset back into the event loop.
type passphraseResetMsg struct {
	notice string
	err    error
}

func (m *Model) hasRecoveryKey() bool {
	v := m.secrets.Vault()
	return v != nil && v.HasRecoveryKey()
}

// withReset adds the way over the recovery key to the prompt q. Whether there is one is read as the prompt opens (see
// canReset), since a dialog built anew loses what is typed.
func (m *Model) withReset(q ask) ask {
	if m.canReset {
		q.answers = slices.Insert(q.answers, 1, kittui.Answer{Action: actNext, Label: hintLabelID("{next} forgotten")})
	}
	return q
}

// openReset asks for the recovery key over the open passphrase prompt.
func (m *Model) openReset() tea.Cmd {
	if m.vaultBusy {
		return nil
	}
	m.clearMessages()
	if m.canReset = m.hasRecoveryKey(); !m.canReset {
		m.fail = tr(tResetGone)
		return nil
	}
	m.reset = &passphraseReset{}
	return nil
}

// overlayAsk is the question that stands over whatever screen is open: a new recovery key, or a step of the reset.
func (m *Model) overlayAsk() (ask, bool) {
	switch {
	case m.recovery != nil:
		return m.recoveryAsk(), true
	case m.reset != nil:
		return m.resetAsk(), true
	}
	return ask{}, false
}

func (m *Model) answerOverlay(act action) (cmd tea.Cmd, open bool) {
	switch {
	case m.recovery != nil:
		return m.answerRecovery(act), true
	case m.reset != nil:
		return m.answerReset(act), true
	}
	return nil, false
}

func (m *Model) resetAsk() ask {
	r := m.reset
	if r.step == resetDone || r.step == resetLeft {
		return r.endAsk()
	}
	q := ask{title: tResetTitle, question: tr(tResetHint), input: true, masked: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} ok")},
			{Action: actBack, Label: hintLabelID("{back} to the passphrase")}}}
	switch r.step {
	case resetNew:
		q.title, q.question = tVaultNewTitle, tr(tVaultNewHint)
	case resetConfirm, resetRunning:
		q.title, q.question = tVaultConfirmTitle, tr(tVaultConfirmHint)
	}
	return q
}

// endAsk is the message of how the reset ended.
func (r *passphraseReset) endAsk() ask {
	question, text := tResetDone, tr(tResetDoneNote)
	if r.step == resetLeft {
		question, text = tResetKept, ""
		if r.problem != "" {
			question, text = tResetFailed, r.problem
		}
	}
	q := ask{title: tResetTitle, question: tr(question), notice: true, settle: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} continue")}}}
	lines := []string{text, r.notice}
	if r.step == resetDone {
		lines = []string{r.problem, text, r.notice}
	}
	for _, line := range lines {
		if line != "" {
			q.details = append(q.details, kittui.DialogLine{Text: line})
		}
	}
	return q
}

func (m *Model) answerReset(act action) tea.Cmd {
	r := m.reset
	switch {
	case r.step == resetRunning, r.step == resetConfirm && act == actEnter && m.vaultBusy:
		return nil
	case r.step == resetDone, r.step == resetLeft:
		if act == actEnter {
			return m.finishReset()
		}
		return nil
	case act == actBack:
		m.clearMessages()
		r.key, r.next, r.step = "", "", resetLeft
		if r.notice == "" {
			return m.finishReset()
		}
		return nil
	case act == actEnter:
		return m.enterReset(m.takeInput())
	}
	return nil
}

// enterReset takes the entry of the open step. A wrong key only shows once the new passphrase is typed too: the core
// checks both in one go, right before it changes anything.
func (m *Model) enterReset(typed string) tea.Cmd {
	r := m.reset
	m.clearMessages()
	switch {
	case r.step == resetKey && strings.TrimSpace(typed) == "":
		m.fail = tr(tResetEmpty)
	case r.step == resetKey:
		r.key, r.step = typed, resetNew
	case r.step == resetNew && typed == "":
		m.fail = tr(tPassphraseEmpty)
	case r.step == resetNew:
		r.next, r.step = typed, resetConfirm
	case typed != r.next:
		r.next, r.step = "", resetNew
		m.fail = tr(tPassphraseMismatch)
	default:
		key := r.key
		r.key, r.next, r.step = "", "", resetRunning
		return m.runReset(key, typed)
	}
	return nil
}

func (m *Model) runReset(key, passphrase string) tea.Cmd {
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyChangingPassphrase)
	svc, unlockAgain := m.svc, tr(tVaultUnlockAgain)
	return func() tea.Msg {
		notice, err := svc.ResetPassphrase(context.Background(), key, passphrase, "", unlockAgain)
		return passphraseResetMsg{notice: notice, err: err}
	}
}

func (msg passphraseResetMsg) apply(m *Model) tea.Cmd {
	m.endVaultWrite()
	r := m.reset
	if msg.notice != "" {
		// A second attempt finds nothing left to lock.
		r.notice = msg.notice
	}
	switch {
	case msg.err == nil:
		r.step = resetDone
	case errors.Is(msg.err, manage.ErrMachineKeyNotRenewed):
		r.step, r.problem = resetDone, tr(tResetMachineKey)
	case errors.Is(msg.err, manage.ErrWrongRecoveryKey):
		r.step = resetKey
		m.fail = tr(tResetWrong)
	case errors.Is(msg.err, manage.ErrNoRecoveryKey):
		r.step, r.problem = resetLeft, tr(tResetGone)
	default:
		r.step, r.problem = resetLeft, msg.err.Error()
	}
	return nil
}

// finishReset returns to the prompt, which now takes the new passphrase for what the person had started. That of a
// change of the passphrase closes, since nothing is left to change.
func (m *Model) finishReset() tea.Cmd {
	changed := m.reset.step == resetDone
	m.reset, m.canReset = nil, m.hasRecoveryKey()
	if !changed || m.vaultOffer == nil || m.vaultOffer.title != tVaultCurrentTitle {
		return nil
	}
	m.vaultOffer = nil
	m.done(tr(tVaultDonePassphrase))
	return m.openVaultForm()
}

// endVaultWrite ends a vault write in flight.
func (m *Model) endVaultWrite() {
	m.vaultBusy = false
	if m.writes > 0 {
		m.writes--
	}
	if m.writes == 0 {
		m.busy = ""
	}
}
