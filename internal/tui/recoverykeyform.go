// The rows of the Vault page that show whether the vault has a recovery key and make, replace or remove it.
package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

const (
	vaultActionMakeKey    = "recovery-make"
	vaultActionReplaceKey = "recovery-replace"
	vaultActionRemoveKey  = "recovery-remove"

	recoveryKeyLabel        = "recovery key"
	makeRecoveryKeyLabel    = "create recovery key"
	replaceRecoveryKeyLabel = "replace recovery key"
	removeRecoveryKeyLabel  = "remove recovery key"
)

func (m *Model) recoveryKeyFields() []field {
	if !m.hasRecoveryKey() {
		return []field{textField(recoveryKeyLabel, tr(tRecoveryStateNone), true),
			vaultActionField(vaultActionMakeKey, makeRecoveryKeyLabel, tr(tRecoveryMakeHint), tr(tRecoveryMakeDetail))}
	}
	return []field{textField(recoveryKeyLabel, tr(tRecoveryStatePresent), true),
		vaultActionField(vaultActionReplaceKey, replaceRecoveryKeyLabel, tr(tRecoveryReplaceHint), tr(tRecoveryReplaceDetail)),
		vaultActionField(vaultActionRemoveKey, removeRecoveryKeyLabel, tr(tRecoveryRemoveHint), tr(tRecoveryRemoveDetail))}
}

// startRecoveryKeyAction names what follows and asks for the current passphrase, also in an open admin session: a
// recovery key sets a new passphrase, so a window left open must not be enough for one.
func (m *Model) startRecoveryKeyAction(action string) tea.Cmd {
	if m.recoveryKeyChanged(action) {
		return nil
	}
	title, question := tRecoveryMakeTitle, tRecoveryMakeAsk
	switch action {
	case vaultActionReplaceKey:
		title, question = tRecoveryReplaceTitle, tRecoveryReplaceAsk
	case vaultActionRemoveKey:
		title, question = tRecoveryRemoveTitle, tRecoveryRemoveAsk
	}
	return m.startVaultCurrentPassphrase(title, tr(question), func(proof manage.AdminProof, passphrase string) tea.Cmd {
		switch {
		case m.recoveryKeyChanged(action):
			return nil
		case action == vaultActionRemoveKey:
			return m.removeRecoveryKey(proof, passphrase)
		}
		return m.makeRecoveryKey(passphrase, func() tea.Cmd { return m.recoveryKeyMade(proof) }, nil)
	})
}

// recoveryKeyChanged reports, and tells, that another window or a terminal made or removed the recovery key since the
// page offered action, whose question then named the wrong consequence.
func (m *Model) recoveryKeyChanged(action string) bool {
	if m.hasRecoveryKey() == (action != vaultActionMakeKey) {
		return false
	}
	m.openVaultForm()
	m.warn(tr(tRecoveryChangedElsewhere))
	return true
}

// recoveryKeyMade brings the page in line under the view of the new key. Making it also unlocked a locked vault, so the
// admin session that proof starts can now read its time.
func (m *Model) recoveryKeyMade(proof manage.AdminProof) tea.Cmd {
	m.noteWindowKey()
	m.startAdminSession(proof)
	if m.section != sectionVault || m.screen != screenForm {
		return nil
	}
	return m.openVaultForm()
}

func (m *Model) removeRecoveryKey(proof manage.AdminProof, passphrase string) tea.Cmd {
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyRemovingRecovery)
	svc := m.svc
	return func() tea.Msg {
		notice, err := svc.RemoveRecoveryKey(context.Background(), passphrase)
		return vaultActionMsg{action: vaultActionRemoveKey, proof: proof, err: err, procNote: notice}
	}
}
