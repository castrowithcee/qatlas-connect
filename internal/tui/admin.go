// The admin session that gates every managing action of the editor behind the vault's passphrase, once the
// vault is encrypted. The editor itself always opens read-only; the first managing action of this run asks
// for the passphrase in a masked screen of its own, never on this process's terminal (see tuiSecrets in
// internal/cli), and a right answer keeps only this window in "admin mode" until the admin session time
// stored in the vault's settings passes without a key press. Every other window, and the vault process a
// Linux, macOS, or Windows build may hold unlocked outside this run, never shares it: the passphrase is the
// proof the session rests on, not merely the vault's own unlocked state (see vault.VerifyPassphrase, which
// checks it without relying on either).
package tui

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// adminAuth is the masked admin passphrase dialog requireAdmin opens while it is waiting for one, and nil
// otherwise. It never confirms a fresh passphrase twice, unlike vaultOffer: it only ever checks one that
// already exists.
type adminAuth struct {
	// locked says whether the vault itself needs unlocking too ("Unlock vault to continue"), or is already
	// unlocked in this process and only lacks a session ("Admin passphrase needed to save").
	locked bool
	// back is the screen to return to on esc or a cancelled retry: whatever screen requireAdmin was called
	// from, so a cancelled check never stops on the dialog itself and never invents a different one.
	back screen
	// action is what requireAdmin was asked to gate; it runs only once the passphrase proves admin.
	action func(manage.AdminProof) tea.Cmd
}

// adminVerifiedMsg carries the outcome of checking a typed admin passphrase back into the event loop: it may
// have to unlock the vault or merely verify it, either of which does the scrypt work of internal/vault, so
// it never runs on the event loop itself.
type adminVerifiedMsg struct {
	// asked is the dialog the passphrase was typed into.
	asked  *adminAuth
	proof  manage.AdminProof
	err    error
	locked bool
	back   screen
	action func(manage.AdminProof) tea.Cmd
}

// requireAdmin gates a managing action behind this window's admin session. It runs action at once when
// there is nothing an admin session could apply to at all: no vault is configured for this run, or the
// vault holds no passphrase because it does not exist yet or was never encrypted, since an unencrypted
// vault has no passphrase to prove and so no admin session either. It also runs action at once, after
// renewing this window's idle deadline, while a session is already active. A vault whose state cannot even
// be read fails closed instead: action does not run, and the error is reported the same way any other
// refused save is, on whatever screen requireAdmin was called from, with the field it was called on left
// exactly as typed. Otherwise it opens the masked admin passphrase dialog first, titled "Unlock vault to
// continue" for a locked vault (which unlocks it and starts the session together, in one passphrase) or
// "Admin passphrase needed to save" for one that is already unlocked but has no session of its own yet;
// action runs only once the right passphrase proved either. Cancelling it (esc), or simply not finishing
// it, runs nothing: whatever screen opened it is left exactly as it was, with every unsaved field still
// there.
//
// action gets the proof a core function demands. It covers the action to its end, whatever the admin session
// does meanwhile: with an admin session time of 0 no session ever holds it.
func (m *Model) requireAdmin(action func(manage.AdminProof) tea.Cmd) tea.Cmd {
	// A rename in flight rewrites entries and secrets that any other change could meet halfway.
	if m.renaming {
		m.say(tr(tChangeWait, m.busy))
		return nil
	}
	proof, locked, err := manage.BeginAdmin(m.secrets.Vault())
	if err != nil {
		// Failing open here would let a managing action through without ever having checked whether the
		// vault is even encrypted, let alone unlocked: refuse it instead, the same way every other write
		// this editor cannot safely attempt is refused, and leave the caller's own screen and fields alone.
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	if proof.Granted() {
		return action(proof)
	}
	if proof, ok := m.admin.Authorize(m.adminTimeout()); ok {
		return action(proof)
	}
	m.openAdminPrompt(locked, m.screen, action)
	return nil
}

// openAdminPrompt opens the masked admin passphrase dialog. back is the screen a cancelled or abandoned
// check returns to; it is captured once, by requireAdmin's first call, and threaded through every retry a
// wrong passphrase causes (see handleAdminVerified), so a retry never moves the fallback to the dialog
// itself.
func (m *Model) openAdminPrompt(locked bool, back screen, action func(manage.AdminProof) tea.Cmd) {
	m.dropQuestion()
	m.adminAuth = &adminAuth{locked: locked, back: back, action: action}
	m.screen, m.canReset = screenAdminAuth, m.hasRecoveryKey()
	m.clearMessages()
}

// answerAdminAuth answers the admin passphrase dialog.
func (m *Model) answerAdminAuth(act action) tea.Cmd {
	a := m.adminAuth
	switch act {
	case actBack:
		m.adminAuth = nil
		m.screen = a.back
		m.say(tr(tCancelled))
	case actNext:
		return m.openReset()
	case actEnter:
		if m.vaultBusy {
			// The scrypt work of an earlier attempt on this very dialog is still running: starting a second
			// one over it, on the same vault.Vault, would race it, the same reason every other vault check
			// or write in this editor is guarded the same way (see vaultBusy's own comment).
			return nil
		}
		typed := m.takeInput()
		m.clearMessages()
		if typed == "" {
			m.fail = tr(tPassphraseEmpty)
			return nil
		}
		return m.verifyAdminPassphrase(typed, a)
	}
	return nil
}

// verifyAdminPassphrase checks the typed passphrase, as a command so the scrypt work it does never runs on
// the event loop: unlocking a locked vault with vault.Vault.Unlock, the same call 'qconnect credential set'
// makes for requireAdmin's CLI counterpart (see internal/cli/admin.go), or, for one already unlocked in this
// process, verifying it without any other side effect with vault.Vault.VerifyPassphrase, the same call the
// vault form's own "change passphrase" already uses. Either is the one existing
// check the vault owns; this never repeats or reimplements it.
func (m *Model) verifyAdminPassphrase(passphrase string, a *adminAuth) tea.Cmd {
	v := m.secrets.Vault()
	if v == nil {
		m.fail = tr(tVaultNone)
		return nil
	}
	m.vaultBusy = true
	m.busy = tr(tBusyChecking)
	return func() tea.Msg {
		proof, err := manage.VerifyAdmin(v, passphrase)
		return adminVerifiedMsg{asked: a, proof: proof, err: err, locked: a.locked, back: a.back, action: a.action}
	}
}

// handleAdminVerified decides what requireAdmin's caller asked for once the check answers. A wrong
// passphrase reopens the very same dialog with the error shown, exactly the way the vault form's own current-
// passphrase check already does; any other failure ends the check on the screen it was opened from. The
// right passphrase starts, or renews, the admin session and runs the gated action. The answer for a dialog
// that was cancelled does neither, also when another one is open by now.
func (m *Model) handleAdminVerified(msg adminVerifiedMsg) tea.Cmd {
	if m.adminAuth != msg.asked {
		return m.dropUnlock(msg.err)
	}
	m.vaultBusy, m.busy = false, ""
	if msg.err != nil {
		if errors.Is(msg.err, manage.ErrWrongPassphrase) {
			m.openAdminPrompt(msg.locked, msg.back, msg.action)
			m.fail = tr(tPassphraseWrong)
			return nil
		}
		m.fail = m.redactor.Apply(msg.err.Error())
		m.adminAuth = nil
		m.screen = msg.back
		return nil
	}
	m.adminAuth = nil
	// The dialog itself changed m.screen to show it; restore whatever it was when requireAdmin was called,
	// exactly as an ungated call to action would have found it, before action runs and decides for itself
	// where the screen goes from there.
	m.screen = msg.back
	// The passphrase may just have unlocked the vault in this window, and moved it to a post-quantum key.
	m.noteWindowKey()
	m.startAdminSession(msg.proof)
	if msg.locked {
		return tea.Batch(msg.action(msg.proof), m.followKeyMove())
	}
	return msg.action(msg.proof)
}

// dropUnlock ends a passphrase check whose dialog was cancelled. The vault may have been unlocked all the same,
// so what this window shows of it follows, but no admin session starts.
func (m *Model) dropUnlock(err error) tea.Cmd {
	m.vaultBusy, m.busy = false, ""
	if err != nil {
		return nil
	}
	m.noteWindowKey()
	m.RefreshAdminTimeout()
	return m.followKeyMove()
}

// adminAuthAsk is the masked admin passphrase dialog, in the pattern of the masked vault passphrase prompt
// (see vaultOfferAsk).
func (m *Model) adminAuthAsk() ask {
	q := ask{title: tAdminTitleSave, question: m.adminSessionHint(), input: true, masked: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} ok")},
			{Action: actBack, Label: hintLabelID("{back} cancel, nothing saved")}}}
	if m.adminAuth.locked {
		q.title, q.question = tAdminTitleUnlock, tr(tAdminHintUnlock)
		q.answers[0].Label = hintLabelID("{enter} unlock")
	}
	return m.withReset(q)
}

// adminSessionHint says how long this window's admin session will stay open once the passphrase proves it,
// rounded to minutes, or, for an admin session time of 0, that it will not stay open at all. It is only
// asked for a vault this process holds unlocked, whose stored time is known; a locked one has its own text.
func (m *Model) adminSessionHint() string {
	timeout := m.adminTimeout()
	if timeout <= 0 {
		return tr(tAdminTimeoutZero)
	}
	minutes := int(timeout.Round(time.Minute) / time.Minute)
	return tr(tAdminUnlocksUntil, minutes)
}

// startAdminSession begins, or renews, this window's admin session with the proof a passphrase just gave: through
// requireAdmin, or through any other flow of this editor that already verifies the vault's actual passphrase
// on its own, such as the vault form's "change passphrase" and "migrate
// credentials.yaml" (see handleVaultAction and handleVaultPassphraseVerified in vaultsettings.go): each of
// those is every bit as much a proof of admin as answering requireAdmin's own dialog, and asking twice in the
// same breath would only be worse for no more security. With an admin session time of 0 the session keeps no
// deadline, so adminSessionActive is never true and every next managing action asks again. The time is
// read again first: the proof may just have unlocked the vault, which is what makes the stored time readable.
func (m *Model) startAdminSession(proof manage.AdminProof) {
	m.RefreshAdminTimeout()
	m.admin.Grant(proof, m.adminTimeout())
}

// touchAdminSession renews this window's idle deadline to the admin session time from now.
func (m *Model) touchAdminSession() { m.admin.Touch(m.adminTimeout()) }

// adminTimeout is the admin session time of this run's vault, cached by RefreshAdminTimeout so that drawing
// and key handling never read settings.age. A model that never refreshed reads it once.
func (m *Model) adminTimeout() time.Duration {
	if !m.adminTimeoutRead {
		m.RefreshAdminTimeout()
	}
	return m.adminTimeoutValue
}

// RefreshAdminTimeout reads the admin session time from the effective settings of this run's vault (see
// manage.AdminTimeout) and caches it, and the maximum unlock duration of this window's own key beside it
// (see manage.MaxUnlock). Call it whenever the vault's state or its settings.age may have
// changed: after an unlock or lock, a proven passphrase, and a saved change of the settings. The time is
// never taken from the configuration file. A locked vault, which cannot read settings.age, or an untrusted
// settings.age gives 0: every managing action asks for the passphrase.
func (m *Model) RefreshAdminTimeout() {
	m.adminTimeoutValue, m.adminTimeoutRead = manage.AdminTimeout(m.secrets.Vault()), true
	m.vaultMaxUnlock = manage.MaxUnlock(m.secrets.Vault())
	m.vaultKeptHere = manage.KeepUnlocked(m.secrets.Vault())
}

// adminSessionActive reports whether this window's admin session is active right now.
func (m *Model) adminSessionActive() bool { return m.admin.Active() }

// touchAdminSessionIfActive renews the session's idle deadline on every key this editor handles, whatever
// screen it lands on: activity means any key press in this window, not only the managing actions the
// session gates, so reading around the editor keeps a session alive the same way changing something does.
// It never starts a session on its own; only requireAdmin, or one of the flows startAdminSession's own
// comment names, does that.
func (m *Model) touchAdminSessionIfActive() { m.touchAdminSession() }

// endAdminSession ends this window's admin session.
func (m *Model) endAdminSession() { m.admin.End() }

// AdminSessionActive reports whether this window's admin session is active right now: other parts of this
// editor that need to show or use that state can ask this instead of duplicating the idle-timeout
// arithmetic.
func (m *Model) AdminSessionActive() bool { return m.adminSessionActive() }

// AdminSessionRemaining reports how long this window's admin session stays active, or zero when there is
// none right now (also true for an admin session time of 0, which never keeps one at all). Rounding it to
// minutes for a header belongs to that header, not here.
func (m *Model) AdminSessionRemaining() time.Duration { return m.admin.Remaining() }
