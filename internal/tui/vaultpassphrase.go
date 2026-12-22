// The flows that change the vault's passphrase or turn its encryption off, split from the vault form
// (vaultsettings.go) without a change of behaviour.
package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// startVaultChangePassphrase asks for the current passphrase once, verifies it, then chains into asking for
// the new one twice, and changes the passphrase with both. See startVaultCurrentPassphrase for why the
// current passphrase is checked before anything else is asked.
func (m *Model) startVaultChangePassphrase() tea.Cmd {
	return m.startVaultCurrentPassphrase(
		tVaultCurrentTitle,
		tr(tVaultCurrentHintNew),
		m.startVaultNewPassphrase,
	)
}

// vaultPassphraseVerifiedMsg carries the outcome of checking the vault's current passphrase before asking
// for anything a wrong one would make pointless: a new passphrase typed twice, or the explicit confirmation
// before turning encryption off. See startVaultCurrentPassphrase.
type vaultPassphraseVerifiedMsg struct {
	// visit is the visit of the vault form the passphrase was typed in (see Model.vaultVisit).
	visit      int
	passphrase string
	err        error
	title      textID
	hint       string
	next       func(passphrase string) tea.Cmd
}

// startVaultCurrentPassphrase asks for the vault's current passphrase and verifies it asynchronously, since
// that decrypts key.age, before calling next with it. A wrong passphrase reopens this very prompt with the
// error shown, instead of moving on to ask for a new passphrase or an explicit confirmation that would only
// be typed for nothing; esc still cancels back to the vault form, unchanged, at any point. It is how
// 'change passphrase' and 'turn off encryption' both start.
func (m *Model) startVaultCurrentPassphrase(title textID, hint string, next func(string) tea.Cmd) tea.Cmd {
	m.openVaultOffer(title, hint, false, false,
		func(offer vault.PassphraseFunc) tea.Cmd {
			current, _ := offer("")
			// The offer's own prompt is gone the moment resume runs (see answerVaultOffer); the form is what
			// shows the check running, the same way it shows every other vault write in flight.
			m.screen = screenForm
			return m.verifyVaultPassphrase(current, title, hint, next)
		},
		m.cancelVaultPrompt,
	)
	return nil
}

// verifyVaultPassphrase checks current against the vault's key.age, without unlocking or changing anything
// else (see vault.Vault.VerifyPassphrase), as a command so the scrypt work it does never runs on the event
// loop; vaultBusy blocks a second vault write, or another such offer, from starting before it is done.
func (m *Model) verifyVaultPassphrase(current string, title textID, hint string, next func(string) tea.Cmd) tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	m.vaultBusy = true
	m.busy = tr(tBusyVerifying)
	visit := m.vaultVisit
	return func() tea.Msg {
		return vaultPassphraseVerifiedMsg{visit: visit, passphrase: current, err: v.VerifyPassphrase(current),
			title: title, hint: hint, next: next}
	}
}

// handleVaultPassphraseVerified decides what startVaultCurrentPassphrase's caller asked for once the check
// answers. A wrong passphrase reopens the same prompt with the short error every wrong vault passphrase is
// reported with; any other failure, such as an unreadable key.age, ends the flow on the form the same way
// every other vault action failure does. The right passphrase starts, or renews, this window's admin session
// (see startAdminSession) and runs next with it: this check is every bit the proof of admin requireAdmin's
// own dialog would ask for, and asking twice over would only add friction, not security. The answer for a form
// that was left does none of it, also when the form is open again by now.
func (m *Model) handleVaultPassphraseVerified(msg vaultPassphraseVerifiedMsg) tea.Cmd {
	m.vaultBusy = false
	m.busy = ""
	if msg.visit != m.vaultVisit {
		return nil
	}
	if msg.err != nil {
		if errors.Is(msg.err, vault.ErrWrongPassphrase) {
			cmd := m.startVaultCurrentPassphrase(msg.title, msg.hint, msg.next)
			m.fail = tr(tPassphraseWrong)
			return cmd
		}
		m.fail = m.redactor.Apply(msg.err.Error())
		return nil
	}
	m.startAdminSession()
	return msg.next(msg.passphrase)
}

func (m *Model) startVaultNewPassphrase(current string) tea.Cmd {
	m.openVaultOffer(
		tVaultNewTitle,
		tr(tVaultNewHint),
		false, true,
		func(offer vault.PassphraseFunc) tea.Cmd {
			newPassphrase, _ := offer("")
			m.screen = screenForm
			return m.runVaultChangePassphrase(current, newPassphrase)
		},
		m.cancelVaultPrompt,
	)
	return nil
}

func (m *Model) runVaultChangePassphrase(current, newPassphrase string) tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyChangingPassphrase)
	svc := m.svc
	unlockAgain := tr(tVaultUnlockAgain)
	return func() tea.Msg {
		// A passphrase is changed because the old one should no longer open the vault; a vault process
		// unlocked with it would keep the vault open regardless, so it is locked first, the way 'qconnect
		// vault passphrase' already does.
		note := svc.LockVaultProcess(context.Background(), "", unlockAgain)
		return vaultActionMsg{
			action: vaultActionPassphrase, err: v.ChangePassphrase(current, newPassphrase), procNote: note,
		}
	}
}

// startVaultDecrypt asks for the current passphrase once, verifies it, then the explicit y/n confirmation,
// and turns encryption off with the passphrase once it is answered y. See startVaultCurrentPassphrase for
// why the current passphrase is checked before the confirmation is ever asked.
func (m *Model) startVaultDecrypt() tea.Cmd {
	return m.startVaultCurrentPassphrase(
		tVaultCurrentTitle,
		tr(tVaultCurrentHintOff),
		func(current string) tea.Cmd {
			m.decryptPassphrase = current
			m.decryptConfirm = true
			m.screen = screenConfirm
			m.clearMessages()
			return nil
		},
	)
}

// decryptVaultFn is (*vault.Vault).Decrypt; a test replaces it to open a vault process just before it.
var decryptVaultFn = (*vault.Vault).Decrypt

func (m *Model) runVaultDecrypt(passphrase string) tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyDecrypting)
	svc := m.svc
	noUnlock := tr(tVaultNoUnlocking)
	return func() tea.Msg {
		// Once the vault is decrypted, its recipient is gone and a vault process could not be checked, nor
		// therefore asked to lock, any more; it would hold the secrets until its idle timeout. Locking first
		// mirrors 'qconnect vault decrypt'.
		note, err := svc.DecryptVault(context.Background(), "", noUnlock,
			func() error { return decryptVaultFn(v, passphrase) })
		return vaultActionMsg{action: vaultActionDecrypt, err: err, procNote: note}
	}
}
