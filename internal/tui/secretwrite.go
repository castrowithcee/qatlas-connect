package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// setSecretOf is manage.Service.SetSecret behind checkUnchanged.
func setSecretOf(svc *manage.Service, cfg *config.Config, w manage.SecretWrite) (manage.SecretOutcome, error) {
	if err := checkUnchanged(svc, cfg, w.Name); err != nil {
		return manage.SecretOutcome{}, err
	}
	return svc.SetSecret(context.Background(), cfg, w)
}

// deleteSecretOf is manage.Service.DeleteSecret behind checkUnchanged.
func deleteSecretOf(svc *manage.Service, cfg *config.Config, w manage.SecretWrite) (manage.SecretOutcome, error) {
	if err := checkUnchanged(svc, cfg, w.Name); err != nil {
		return manage.SecretOutcome{}, err
	}
	return svc.DeleteSecret(context.Background(), cfg, w)
}

// checkUnchanged reads the configuration again and returns a *config.ConflictError when the credential name of
// cfg was renamed, replaced or moved to another store since: a secret goes by name and store, so it would land
// where nothing reads it.
func checkUnchanged(svc *manage.Service, cfg *config.Config, name string) error {
	seen, ok := cfg.Credentials[name]
	if !ok {
		return nil
	}
	now, _, err := svc.Load()
	var notFound *config.NotFoundError
	if err != nil && !errors.As(err, &notFound) {
		return err
	}
	if err == nil {
		if cred, ok := now.Credentials[name]; ok && cred.ID == seen.ID && cred.Type == seen.Type {
			return nil
		}
	}
	return &config.ConflictError{Path: svc.Path()}
}

// credentialChanged handles a write checkUnchanged refused. It leaves the credential's form, which still shows
// the former store, so that repeating the write there cannot go to it.
func (m *Model) credentialChanged(msg writtenMsg) tea.Cmd {
	earlier := m.fail
	var cmd tea.Cmd
	if m.section == sectionCredentials && m.screen == screenForm && m.editing == msg.credential {
		cmd = m.showList()
	}
	m.conflicted(msg.err)
	if earlier != "" {
		m.fail = earlier + "; " + m.fail
	}
	return cmd
}

// handleWritten applies the outcome of one write or delete.
//
// Nothing is dropped here. A generation counter is right for a question, where only the newest answer
// matters, and wrong for a write, where each one changed something and each outcome belongs to the user: a
// second write must not report success over the failure of the first. A failure therefore stays on screen
// even when a later write succeeded, and two failures are shown together.
func (m *Model) handleWritten(msg writtenMsg) tea.Cmd {
	if m.writes > 0 {
		m.writes--
	}
	if m.writes == 0 {
		m.busy = ""
	}
	if msg.vault {
		m.vaultBusy = false
	}

	if errors.Is(msg.err, config.ErrConflict) {
		return m.credentialChanged(msg)
	}
	if msg.err != nil {
		text := m.redactor.Apply(m.explain(msg.err, msg.credential, msg.role))
		if m.fail == "" {
			m.fail = text
		} else {
			m.fail += "; " + text
		}
	} else if m.fail == "" {
		m.status = msg.done
		if msg.procWarning != "" {
			m.status += "; " + msg.procWarning
		}
		m.addWarning(msg.revocation)
		// Storing or removing a vault secret can change the credential entry a connection's fingerprint
		// is checked against (see vault.Fingerprint), which can open it; the write approved whatever it
		// newly opened, the same way a form save does (see autoApprove).
		m.status += approvalNote(msg.approval, m.redactor)
	} else {
		if msg.revocation != "" {
			// A revocation the provider may not have taken is never hidden behind another failure.
			m.fail += "; " + msg.revocation
		}
		if note := approvalNote(msg.approval, m.redactor); note != "" {
			// An approval is never silent: with a failure already on screen the note joins it.
			m.fail += note
		}
	}
	if msg.vault {
		// A vault role is never asked about here: its state comes from vaultRoleState, a synchronous local
		// file check, never from this asynchronous keyring refresh.
		return nil
	}
	// The rows are refreshed after a failure too: a delete that only cleared one place, or a write that
	// went nowhere, is exactly when the shown source must no longer be the one from before.
	return m.refreshSources([]credQuery{{
		name: msg.credential, cred: config.Credential{Type: config.CredentialTypeKeyring},
	}})
}
