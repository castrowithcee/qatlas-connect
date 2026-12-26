// The first start without a vault: a short introduction, the new passphrase, its recovery key, then the guided
// setup.
package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

const vaultActionCreate = "create"

// firstVault is the screen the introduction and the passphrase prompt stand over.
type firstVault struct{ back screen }

// askFirstVault opens the introduction as the editor starts, when there is no vault at all.
func (m *Model) askFirstVault() {
	if m.firstStart && m.vaultUnlock == nil && m.vaultRead().missing() {
		m.openFirstVault()
	}
}

func (m *Model) openFirstVault() {
	if m.vaultBusy {
		m.say(tr(tVaultWriteBusy))
		return
	}
	if m.startOverInterrupted() {
		// The new vault is still to be made, and the person is told where the old one went.
		m.openStartOver()
		return
	}
	m.dropQuestion()
	m.firstVault = &firstVault{back: m.screen}
	m.screen = screenFirstVault
	m.clearMessages()
}

// firstVaultSteps is the Overview's first next step while there is no vault.
func (m *Model) firstVaultSteps() []overviewItem {
	if !m.vaultRead().missing() {
		return nil
	}
	return []overviewItem{{text: tr(tStepFirstVault), target: sectionVault, firstVault: true}}
}

func (m *Model) openOverviewItem(item overviewItem) tea.Cmd {
	if item.firstVault {
		m.openFirstVault()
		return nil
	}
	return m.openSection(item.target)
}

// vaultPromptAsk is the question of the introduction or of a vault passphrase prompt.
func (m *Model) vaultPromptAsk() (ask, bool) {
	switch {
	case m.screen == screenFirstVault && m.firstVault != nil:
		return m.firstVaultAsk(), true
	case m.screen == screenVaultOffer && m.vaultOffer != nil:
		return m.vaultOfferAsk(), true
	}
	return ask{}, false
}

func (m *Model) answerVaultPrompt(act action) tea.Cmd {
	if m.screen == screenFirstVault {
		return m.answerFirstVault(act)
	}
	return m.answerVaultOffer(act)
}

// beneathVaultPrompt is the screen the introduction or a vault passphrase prompt stands over.
func (m *Model) beneathVaultPrompt() screen {
	switch {
	case m.firstVault != nil:
		return m.firstVault.back
	case m.imp != nil:
		return screenTransfer
	case m.wizard != nil && m.wizard.step == stepSummary:
		return screenSummary
	}
	return screenForm
}

func (m *Model) firstVaultAsk() ask {
	return ask{title: tFirstVaultTitle, question: tr(tFirstVaultIntro), consequence: tr(tFirstVaultProtected),
		details: []kittui.DialogLine{{Text: tr(tFirstVaultRecovery)}, {Text: tr(tFirstVaultLost), Style: kittui.StyleWarn}}, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} continue")},
			{Action: actBack, Label: hintLabelID("{back} later")}}}
}

func (m *Model) answerFirstVault(act action) tea.Cmd {
	switch act {
	case actBack:
		return m.leaveFirstVault()
	case actEnter:
		back := m.firstVault.back
		m.openVaultOfferFor(tFirstPassphraseTitle, tr(tFirstPassphraseHint), true,
			func(offer func(string) (string, error)) tea.Cmd {
				passphrase, _ := offer("")
				m.screen, m.firstVault = back, nil
				return m.createFirstVault(passphrase)
			},
			m.leaveFirstVault)
	}
	return nil
}

func (m *Model) leaveFirstVault() tea.Cmd {
	m.screen, m.firstVault = m.firstVault.back, nil
	m.say(tr(tFirstVaultLater))
	return nil
}

// createFirstVault makes the vault as a command, shows its recovery key, hands it to a vault process (see
// handleVaultAction) and offers the guided setup, unless the person moved on.
func (m *Model) createFirstVault(passphrase string) tea.Cmd {
	v := m.secrets.Vault()
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyEncrypting)
	next := m.resumeAt(func() tea.Cmd { m.askSetupTemplate(); return nil })
	return func() tea.Msg {
		proof, err := manage.CreateVault(v, passphrase)
		if err != nil {
			return vaultActionMsg{action: vaultActionCreate, err: err}
		}
		return vaultActionMsg{action: vaultActionCreate, proof: proof, passphrase: passphrase, next: next}
	}
}
