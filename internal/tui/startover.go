// The way out where the passphrase and the recovery key are both lost: the vault is set aside, still encrypted, and an
// empty one takes its place.
package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	vaultActionStartOver = "start-over"
	startOverLabel       = "start over"
)

type startOverStep int

const (
	startOverAsk startOverStep = iota
	startOverNew
	startOverConfirm
	startOverRunning
	// startOverDone tells what is kept and what is missing, and startOverCopies which unencrypted copies go next.
	startOverDone
	startOverCopies
	startOverFailed
)

// vaultStartOver is that way while it is open, over a prompt for the passphrase, the reset or the screen it was
// started from. Only this holds the new passphrase, until the recovery key of the new vault is made with it.
type vaultStartOver struct {
	step startOverStep
	// interrupted says that an earlier attempt was cut short, and hasKey that a recovery key can still be tried.
	interrupted, hasKey bool
	// unsaved is what becomes of the changes nobody saved yet, "" for none.
	unsaved textID
	next    string
	// about is the vault it was asked about (see manage.VaultOnDisk).
	about   string
	done    manage.StartedOver
	problem string
}

// startedOverMsg carries the outcome of runStartOver back into the event loop.
type startedOverMsg struct {
	done manage.StartedOver
	err  error
}

func (m *Model) canStartOver() bool { return m.svc != nil && m.svc.CanStartOver() == nil }

func (m *Model) startOverInterrupted() bool { return manage.StartOverInterrupted(m.secrets.Vault()) }

// startOverBlocked reports work in flight that starting over must not race.
func (m *Model) startOverBlocked() bool { return m.vaultBusy || m.writes > 0 || m.renaming }

// firstSecretWaits reports that the prompt of openNewVaultOffer is open under starting over.
func (m *Model) firstSecretWaits() bool {
	return m.screen == screenVaultOffer && m.vaultOffer != nil && m.vaultOffer.twice
}

// openStartOver asks whether to start over, on top of whatever is open.
func (m *Model) openStartOver() tea.Cmd {
	if m.startOverBlocked() {
		m.say(tr(tVaultWriteBusy))
		return nil
	}
	m.clearMessages()
	if err := m.svc.CanStartOver(); err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	s := &vaultStartOver{interrupted: m.startOverInterrupted(), about: manage.VaultOnDisk(m.secrets.Vault())}
	s.hasKey = !s.interrupted && m.hasRecoveryKey()
	switch {
	case m.firstSecretWaits():
		s.unsaved = tStartOverThenStores
	case !m.unsaved():
	case m.section == sectionVault:
		s.unsaved = tStartOverDropped
	default:
		s.unsaved = tStartOverUnsaved
	}
	m.startOver = s
	return nil
}

func (m *Model) startOverAsk() ask {
	switch s := m.startOver; s.step {
	case startOverAsk:
		return s.questionAsk()
	case startOverNew:
		return s.inputAsk(ask{title: tVaultNewTitle, question: tr(tVaultNewHint)})
	case startOverDone:
		return m.startedOverAsk()
	case startOverCopies:
		return m.plainCopiesAsk()
	case startOverFailed:
		return ask{title: tStartOverTitle, question: tr(tResetFailed), notice: true, settle: actEnter,
			details: []kittui.DialogLine{{Text: s.problem}},
			answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} continue")}}}
	default:
		return s.inputAsk(ask{title: tVaultConfirmTitle, question: tr(tVaultConfirmHint)})
	}
}

func (s *vaultStartOver) questionAsk() ask {
	q := ask{title: tStartOverTitle, question: tr(tStartOverAsk), consequence: tr(tStartOverLost), irreversible: true,
		keep: actNo, danger: actYes, answers: cancelAnswers("{yes} start over")}
	if s.interrupted {
		q.question, q.consequence = tr(tStartOverFinish), tr(tStartOverCutShort)
		q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverLost)})
	}
	q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverKept)})
	if s.hasKey {
		q.answers = slices.Insert(q.answers, 1, kittui.Answer{Action: actNext, Label: hintLabelID("{next} have the key")})
		q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverTryKey), Style: kittui.StyleWarn})
	}
	if s.unsaved != "" {
		q.details = append(q.details, kittui.DialogLine{Text: tr(s.unsaved), Style: kittui.StyleWarn})
	}
	return q
}

func (s *vaultStartOver) inputAsk(q ask) ask {
	q.input, q.masked, q.keep = true, true, actEnter
	q.answers = []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} ok")},
		{Action: actBack, Label: hintLabelID("{back} cancel")}}
	return q
}

// startedOverAsk tells where the old vault is and what the new one lacks. Paths and names come from the disk and the
// configuration, so each is made safe to print.
func (m *Model) startedOverAsk() ask {
	done := m.startOver.done
	q := ask{title: tStartOverTitle, question: tr(tStartOverDone), notice: true, settle: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} continue")}}}
	if len(done.PlainCopies) > 0 {
		// First, so that they are seen without scrolling: the next passphrase typed anywhere deletes them.
		q.details = m.plainCopyLines()
	}
	q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverFolder)})
	q.details = append(q.details, m.safeLines(done.Folders)...)
	if len(done.Credentials) > 0 {
		q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverMissing)})
		q.details = append(q.details, m.safeLines(done.Credentials)...)
		q.details = append(q.details, kittui.DialogLine{Text: tr(tStartOverSecrets)})
	}
	if done.Warning != "" {
		for line := range strings.SplitSeq(done.Warning, "\n") {
			q.details = append(q.details, kittui.DialogLine{Text: m.safeText(line), Style: kittui.StyleWarn})
		}
	}
	return q
}

// plainCopiesAsk has the person confirm on its own that making the recovery key deletes the unencrypted copies.
func (m *Model) plainCopiesAsk() ask {
	return ask{title: tStartOverTitle, question: tr(tStartOverCopies), notice: true, settle: actEnter,
		details: m.plainCopyLines(),
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} delete copies")}}}
}

func (m *Model) plainCopyLines() []kittui.DialogLine {
	lines := append([]kittui.DialogLine{{Text: tr(tStartOverCopiesNote), Style: kittui.StyleWarn}},
		m.safeLines(m.startOver.done.PlainCopies)...)
	return append(lines, kittui.DialogLine{Text: tr(tStartOverCopiesWhy), Style: kittui.StyleWarn})
}

func (m *Model) safeLines(texts []string) []kittui.DialogLine {
	lines := make([]kittui.DialogLine, len(texts))
	for i, text := range texts {
		lines[i] = kittui.DialogLine{Prefix: "  ", Text: m.safeText(text)}
	}
	return lines
}

func (m *Model) answerStartOver(act action) tea.Cmd {
	s := m.startOver
	switch s.step {
	case startOverAsk:
		m.answerStartOverQuestion(act)
	case startOverNew, startOverConfirm:
		switch act {
		case actBack:
			m.cancelStartOver()
		case actEnter:
			return m.enterStartOver()
		}
	case startOverDone, startOverCopies:
		if act != actEnter {
			return nil
		}
		if s.step == startOverDone && len(s.done.PlainCopies) > 0 {
			s.step = startOverCopies
			return nil
		}
		return m.finishStartOver()
	case startOverFailed:
		if act != actEnter {
			return nil
		}
		m.startOver = nil
		if m.startOverInterrupted() {
			return m.openStartOver()
		}
		m.dropFirstSecret()
	}
	return nil
}

func (m *Model) answerStartOverQuestion(act action) {
	switch act {
	case actYes:
		m.startOver.step = startOverNew
	case actNext:
		m.startOver = nil
		if m.reset == nil {
			m.reset = &passphraseReset{}
		}
	case actNo, actBack:
		m.cancelStartOver()
	}
}

func (m *Model) cancelStartOver() {
	m.startOver = nil
	m.clearMessages()
	m.say(tr(tCancelled))
	m.dropFirstSecret()
}

// dropFirstSecret closes the prompt for a first secret once starting over ended without a new vault: answered there,
// it would make one and tell nothing of the earlier vault.
func (m *Model) dropFirstSecret() {
	if m.firstSecretWaits() {
		m.leaveScreen()
	}
}

func (m *Model) enterStartOver() tea.Cmd {
	s := m.startOver
	if m.vaultBusy || m.writes > 0 {
		return nil
	}
	typed := m.takeInput()
	m.clearMessages()
	switch {
	case s.step == startOverNew && typed == "":
		m.fail = tr(tPassphraseEmpty)
	case s.step == startOverNew:
		s.next, s.step = typed, startOverConfirm
	case typed != s.next:
		s.next, s.step = "", startOverNew
		m.fail = tr(tPassphraseMismatch)
	case manage.VaultOnDisk(m.secrets.Vault()) != s.about:
		// One made or opened in another window since is not the one the person agreed to lose.
		m.startOver = nil
		m.dropFirstSecret()
		m.fail = tr(tStartOverChanged)
	default:
		s.step = startOverRunning
		return m.runStartOver(typed)
	}
	return nil
}

func (m *Model) runStartOver(passphrase string) tea.Cmd {
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyStartOver)
	svc := m.svc
	return func() tea.Msg {
		done, err := svc.StartOver(context.Background(), passphrase)
		return startedOverMsg{done: done, err: err}
	}
}

func (msg startedOverMsg) apply(m *Model) tea.Cmd {
	m.endVaultWrite()
	// A ctrl+c pressed while it ran does not count for what it tells.
	m.settleQuit()
	// No key and no proof of the old vault counts any more, also where the move was cut short.
	m.endAdminSession()
	m.endWindowKey()
	m.vaultProcessUnlocked, m.vaultProcessEndsAt, m.vaultKeptByProcess = false, time.Time{}, false
	s := m.startOver
	if msg.err != nil {
		s.step, s.next, s.problem = startOverFailed, "", m.safeText(msg.err.Error())
		if m.startOverInterrupted() {
			m.secrets.Vault().Forget()
			if m.adminAuth != nil {
				m.adminAuth.locked = true
			}
		}
	} else {
		s.step, s.done = startOverDone, msg.done
		// A round over the addresses of a service holds a proof of its own.
		m.stopTest()
	}
	m.noteWindowKey()
	m.startAdminSession(msg.done.Proof)
	return tea.Batch(m.reloadShownLogs(), m.loadOverviewActivity())
}

// finishStartOver makes the recovery key of the new vault, which also deletes the unencrypted copies told before. The
// prompt it was opened from closes without what it was for: that belonged to the old vault. Only a first secret goes
// on, which was meant for the new one.
func (m *Model) finishStartOver() tea.Cmd {
	s := m.startOver
	m.startOver, m.reset = nil, nil
	if m.firstSecretWaits() {
		m.done(tr(tStartOverDone))
		return m.makeRecoveryKey(s.next, nil, m.storeFirstSecret(s.next))
	}
	switch m.screen {
	case screenAdminAuth, screenVaultUnlock, screenVaultOffer:
		m.leaveScreen()
	}
	m.rebuildVaultPage()
	m.done(tr(tStartOverDone))
	return m.makeRecoveryKey(s.next,
		func() tea.Cmd {
			cmd := m.handOverVault()
			if m.formState() == m.pristine {
				m.rebuildVaultPage()
			}
			return cmd
		},
		func() tea.Cmd {
			if s.unsaved == tStartOverUnsaved {
				m.addWarning(tr(tStartOverStillOpen))
			}
			return nil
		})
}

// storeFirstSecret closes the prompt for a first secret and returns what stores it with the passphrase the new vault
// got meanwhile. The outcome of that hands the vault over, as after any first secret.
func (m *Model) storeFirstSecret(passphrase string) func() tea.Cmd {
	resume := m.vaultOffer.resume
	m.vaultOffer, m.screen = nil, m.beneathVaultPrompt()
	at := m.vaultSpot()
	return func() tea.Cmd {
		if m.vaultSpot() == at {
			if cmd := resume(func(string) (string, error) { return passphrase, nil }); cmd != nil {
				return cmd
			}
		} else {
			m.addWarning(tr(tStartOverStillOpen))
		}
		return m.handOverVault()
	}
}

// rebuildVaultPage builds the Vault page anew where it is shown, whatever is typed there.
func (m *Model) rebuildVaultPage() {
	if m.section != sectionVault || m.screen != screenForm && !m.pagePreview() {
		return
	}
	at := m.screen
	m.openVaultForm()
	m.screen = at
}
