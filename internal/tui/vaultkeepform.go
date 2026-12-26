package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	keepUnlockedLabel = "keep unlocked"
	keepUnlockedOn    = "on"
	keepUnlockedOff   = "off"
)

// keepUnlockedField is the settings row that keeps the vault unlocked across restarts.
func keepUnlockedField(on bool) field {
	value := keepUnlockedOff
	if on {
		value = keepUnlockedOn
	}
	return choiceField(keepUnlockedLabel, []string{keepUnlockedOff, keepUnlockedOn}, value).
		withHint(tr(tVaultKeepHint)).withDetail(tr(tVaultKeepDetail))
}

// askKeepUnlocked opens the question with the warning before the setting that keeps the vault unlocked is
// written: turning it on writes nothing until it is answered yes.
func (m *Model) askKeepUnlocked(proof manage.AdminProof, next shownSettings) tea.Cmd {
	m.keepConfirm, m.keepProof = &next, proof
	m.screen = screenConfirm
	m.clearMessages()
	return nil
}

// confirmQuestion is the question of screenConfirm: the one about keeping the vault unlocked while it is
// open, else the one confirmAsk selects.
func (m *Model) confirmQuestion() (ask, bool) {
	if m.keepConfirm == nil {
		return m.confirmAsk()
	}
	return ask{
		title:        tAskKeepUnlocked,
		question:     tr(tKeepUnlockedTitle),
		consequence:  tr(tKeepUnlockedConsequence),
		irreversible: true,
		details:      []kittui.DialogLine{{Text: tr(tKeepUnlockedDetail)}},
		answers:      yesNo("{yes} keep it unlocked", "{no}/{back} leave it as it is"),
		keep:         actNo,
	}, true
}

// answerConfirmQuestion answers the question of confirmQuestion: yes writes the settings, no and esc write
// nothing and leave the form as it was.
func (m *Model) answerConfirmQuestion(act action) tea.Cmd {
	next := m.keepConfirm
	if next == nil {
		return m.answerConfirm(act)
	}
	proof := m.keepProof
	m.keepConfirm, m.keepProof, m.screen = nil, manage.AdminProof{}, screenForm
	if act != actYes {
		m.say(tr(tCancelled))
		return nil
	}
	return m.writeVaultSettings(proof, *next)
}
