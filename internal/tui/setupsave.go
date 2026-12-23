package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Saving the guided setup: the admin session, the vault offer before the first secret, the write itself and
// what its outcome leaves behind.

// startSetupSave saves the setup. Committing it is a managing action: requireAdmin gates the
// whole save first, the same way submit does for an ordinary form, before finishSetupSave offers a
// passphrase when the new credential's first secret would create the vault; nothing before this point ever
// touched it, and that offer, answered or cancelled, is the only thing that decides whether it does.
func (m *Model) startSetupSave() tea.Cmd {
	return m.requireAdmin(m.finishSetupSave)
}

func (m *Model) finishSetupSave() tea.Cmd {
	// Captured now, once requireAdmin has run: a locked vault is unlocked by then, so this sees it as it
	// really is instead of failing closed on a state that no longer holds; m.cfg still holds what was
	// loaded, exactly what this function's own candidate is built from (see setupCandidate).
	m.wizard.before = manage.SnapshotApprovals(m.secrets.Vault(), m.cfg)
	plan := m.wizard.plan
	if !plan.newCredential || storageType(plan.storage) != config.CredentialTypeVault {
		return m.saveSetup(nil)
	}
	if m.vaultUnencrypted() {
		return m.withVaultPassphrase(m.finishSetupSave)
	}
	if offerNeeded, err := manage.NeedsPassphraseOffer(m.secrets.Vault()); err != nil || !offerNeeded {
		return m.saveSetup(nil)
	}
	m.openVaultOffer(
		tVaultOfferTitle,
		vaultFirstSecretHint(),
		true,
		func(offer vault.PassphraseFunc) tea.Cmd { return m.saveSetup(offer) },
		func() tea.Cmd { m.screen = screenSummary; m.status = tr(tCancelled); return nil },
	)
	return nil
}

// saveSetup writes what the steps decided. The store may take its time, so the write runs as a command.
// offer is asked for a passphrase only when the new credential's secret would be the vault's very first.
func (m *Model) saveSetup(offer vault.PassphraseFunc) tea.Cmd {
	w := m.wizard
	candidate, built, plan, base := w.candidate, w.built, w.plan, w.base
	w.saving = true
	m.screen = screenSummary
	m.clearMessages()
	m.busy = tr(tPayloadSaving, plan.connection)
	svc, previous := m.svc, m.cfg
	return func() tea.Msg {
		res, err := svc.SaveConnectionSetup(previous, built, base, plan.secrets, offer)
		warning := res.Warning
		if err == nil && res.Logged != "" {
			if warning != "" {
				warning += "; "
			}
			warning += res.Logged
		}
		return setupSavedMsg{cfg: candidate, name: plan.connection, err: err, warning: warning}
	}
}

// setupSaved applies the outcome of the final save.
func (m *Model) setupSaved(msg setupSavedMsg) tea.Cmd {
	m.busy = ""
	w := m.wizard
	if w == nil || m.quitting {
		return nil
	}
	w.saving = false
	if msg.err != nil {
		// Every input stays, secrets included, so the save can be retried or a step changed.
		if m.conflicted(msg.err) {
			m.setupRebase()
			return nil
		}
		m.problems = problemState{}
		if advice := m.setupStoreAdvice(msg.err); advice != "" {
			m.status, m.fail = "", m.redactor.Apply(advice)
			return nil
		}
		m.reportSaveError(msg.err, "", true)
		return nil
	}
	m.adoptSaved(msg.cfg)
	w.saved = msg.name
	// The secrets are where they belong now, and the editor drops its only copy of them.
	w.plan.secrets, w.pages, m.fields = nil, nil, nil
	m.status = tr(tSetupSaved, msg.name)
	if msg.warning != "" {
		m.status += "; " + msg.warning
	}
	// The new connection is approved unless its service trusts certificates nobody agreed to (see
	// autoApprove); any other connection the same save newly opened, such as one sharing the service or
	// credential just created, is approved alongside it.
	sweep := m.autoApprove(w.before, msg.name)
	if m.tester != nil {
		m.status += tr(tSetupPressTToTestIt)
	}
	// Where the secrets of a new credential now resolve from is what the lists and the next setup name.
	cmds := []tea.Cmd{sweep, m.refreshSources(m.keyringQueries())}
	if w.request != "" {
		cmds = append(cmds, m.closeCreated(w.request, msg.name))
	}
	return tea.Batch(cmds...)
}

// setupRebase rebuilds the setup's candidate on the configuration reloaded after a conflict, so the next
// save commits what was decided against what the file holds now. If the steps no longer fit that file, the
// reason is shown and the steps can be changed; the next save is a conflict again until they are.
func (m *Model) setupRebase() {
	w := m.wizard
	built, plan, err := m.setupCandidate(stepEffects)
	if err != nil {
		conflict := m.fail
		m.problems = problemState{}
		m.reportSaveError(err, "", true)
		m.fail = conflict + tr(tSetupTheSetupNoLongerFits) + m.fail
		return
	}
	w.built, w.candidate, w.plan, w.base = built, built.Config, plan, m.rev
	m.fail += tr(tSetupTheSummaryShowsTheSetup)
}

// setupStoreAdvice turns a save that failed on the secret store into the way out, "" for any other error.
func (m *Model) setupStoreAdvice(err error) string {
	if errors.Is(err, secret.ErrUnavailable) || errors.Is(err, secret.ErrDisabled) {
		return tr(tSetupNothingWasSavedThenPress,
			err, secret.StoreAdvice(secret.StoreStateOf(err), platform), valueText(storageLabel, storageEnv))
	}
	return ""
}
