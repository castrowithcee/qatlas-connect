// Setting the passphrase of a vault an earlier release left without one, from every place that needs the vault.
package tui

import tea "charm.land/bubbletea/v2"

// vaultSpot is where the editor stood when it asked for the passphrase. What waited for it goes on only there.
type vaultSpot struct {
	screen  screen
	section section
	editing string
	wizard  *setup
	imp     *importState
}

func (m *Model) vaultSpot() vaultSpot {
	return vaultSpot{screen: m.screen, section: m.section, editing: m.editing, wizard: m.wizard, imp: m.imp}
}

// withVaultPassphrase runs next once the vault can take and hand out secrets: at once, or, for a vault without
// a passphrase, after a person set it. Cancelling runs nothing and changes nothing.
func (m *Model) withVaultPassphrase(next func() tea.Cmd) tea.Cmd {
	if !m.vaultUnencrypted() {
		return next()
	}
	if m.vaultBusy {
		m.status = tr(tVaultWriteBusy)
		return nil
	}
	m.askVaultPassphrase(m.screen, next)
	return nil
}

// askVaultPassphrase asks for the new passphrase of a vault without one, typed masked and twice, and encrypts
// the vault with it. back is the screen shown afterwards; next, when not nil, runs once the vault is encrypted.
func (m *Model) askVaultPassphrase(back screen, next func() tea.Cmd) {
	m.openVaultOfferFor(tVaultEncryptingTitle, tr(tVaultEncryptingHint), true,
		func(offer func(string) (string, error)) tea.Cmd {
			passphrase, _ := offer("")
			m.screen = back
			return m.runVaultEncrypt(passphrase, m.resumeAt(next))
		},
		func() tea.Cmd {
			m.screen = back
			m.status = tr(tVaultPassphraseLater)
			return nil
		})
}

// resumeAt is next bound to where the editor stands now: it does nothing where the person moved on meanwhile.
func (m *Model) resumeAt(next func() tea.Cmd) func() tea.Cmd {
	if next == nil {
		return nil
	}
	at := m.vaultSpot()
	return func() tea.Cmd {
		if m.quitting || m.vaultSpot() != at {
			return nil
		}
		return next()
	}
}

// askMissingPassphrase leads a person to the missing passphrase as the editor starts, unless another question
// is open already.
func (m *Model) askMissingPassphrase() {
	if m.vaultUnlock == nil && m.vaultUnencrypted() {
		m.askVaultPassphrase(m.screen, nil)
	}
}

// joinNotes adds to note where each earlier encrypted vault is kept.
func joinNotes(note string, earlier []string) string {
	for _, dir := range earlier {
		if note != "" {
			note += "; "
		}
		note += tr(tVaultEarlierKept, dir)
	}
	return note
}
