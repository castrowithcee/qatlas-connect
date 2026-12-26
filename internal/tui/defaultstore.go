package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The Defaults section holds, above its list, the store new secrets go to. It needs no connection, so it is a
// stop of its own: up from the first row reaches it, enter changes it.

const keysDefaultStore = "{enter} switch · {down} rows · {command} cmds · {help} help · {quit} quit"

// keyringState is what is known about the system keyring of this machine.
type keyringState int

const (
	keyringUnchecked keyringState = iota
	keyringUsable
	keyringOff
)

type keyringCheckedMsg struct{ err error }

func (msg keyringCheckedMsg) apply(m *Model) tea.Cmd {
	m.keyring = keyringUsable
	if msg.err != nil {
		m.keyring = keyringOff
	}
	m.dropUnusableKeyring()
	return nil
}

// checkKeyring asks whether the keyring can be used. It may take a moment, so it runs as a command.
func (m *Model) checkKeyring() tea.Cmd {
	secrets := m.secrets
	return func() tea.Msg { return keyringCheckedMsg{secrets.StoreReady(context.Background())} }
}

func (m *Model) storeFocused() bool {
	return m.storeFocus && m.section == sectionDefaults && m.screen == screenList && !m.list.Searching()
}

// stopFocused reports whether a line outside the rows has the focus: the default store above them or the
// notice below.
func (m *Model) stopFocused() bool { return m.storeFocused() || m.noticeFocused() }

func (m *Model) updateStop(key tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.storeFocused() {
		return m.updateStoreLine(key)
	}
	return m.updateNotice(key)
}

// aboveList is up from the first row where no filter bar stands above it.
func (m *Model) aboveList() {
	if m.section == sectionDefaults {
		m.storeFocus = true
		return
	}
	m.focusNav()
}

func (m *Model) updateStoreLine(key tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case keyIs(key, actEnter):
		return m.switchDefaultStore(), true
	case keyIs(key, actDown) || keyIs(key, actNext):
		m.storeFocus = false
	case keyIs(key, actUp) || keyIs(key, actBack) || keyIs(key, actPrev):
		m.focusNav()
	case keyIs(key, actQuit) || keyIs(key, actSearch):
		m.storeFocus = false
		return nil, false
	default:
		// The section digits and the other keys of the screen work as on the rows, none of which is meant here.
		_, section := sectionShortcut(key.String())
		return nil, !section
	}
	return nil, true
}

// switchDefaultStore saves the other store as defaults.secret_store, or says why it cannot be chosen.
func (m *Model) switchDefaultStore() tea.Cmd {
	m.clearMessages()
	next := config.CredentialTypeVault
	if m.cfg.SecretStore() == config.CredentialTypeVault {
		next = config.CredentialTypeKeyring
		switch m.keyring {
		case keyringUnchecked:
			m.say(tr(tDefaultStoreChecking))
			return nil
		case keyringOff:
			m.fail = tr(tDefaultStoreKeyringOff)
			return nil
		}
	}
	return m.requireAdmin(func(proof manage.AdminProof) tea.Cmd { return m.saveDefaultStore(proof, next) })
}

func (m *Model) saveDefaultStore(proof manage.AdminProof, store string) tea.Cmd {
	previous, candidate := m.cfg, m.cfg.Clone()
	candidate.Defaults.SecretStore = store
	m.problems = problemState{}
	logged, err := m.svc.SaveConfig(proof, previous, candidate, m.rev)
	if err != nil {
		if !m.conflicted(err) {
			m.reportSaveError(err, "", false)
		}
		return nil
	}
	m.adoptSaved(candidate)
	m.done(tr(tSettingsSaved))
	m.addWarning(logged)
	return nil
}

// listOrStoreKeys is the key text of the list screen, which the store line has its own of.
func (m *Model) listOrStoreKeys() string {
	if m.storeFocused() {
		return keysDefaultStore
	}
	return m.listKeys()
}

// defaultStoreHead draws the line of the default store above the list of the Defaults section, and nothing
// elsewhere. above is the number of lines the screen draws before it, which places its click.
func (m *Model) defaultStoreHead(above, width int, inside func(string) string) string {
	if m.section != sectionDefaults {
		return ""
	}
	var out strings.Builder
	for _, line := range strings.Split(ansi.Wordwrap(m.defaultStoreLine(), width, ""), "\n") {
		if m.storeFocused() {
			line = styles.active.Render(line)
		}
		out.WriteString(inside(line))
	}
	// Under the tab line a click enters the list, as on its rows.
	if m.screen == screenList {
		m.hitDefaultStore(m.workspaceTop()+above, strings.Count(out.String(), "\n"))
	}
	return out.String()
}

// defaultStoreLine names both stores, the saved one in brackets.
func (m *Model) defaultStoreLine() string {
	option := func(store, place string) string {
		text := valueText(storageLabel, place)
		if store == config.CredentialTypeKeyring && m.keyring == keyringOff {
			text += " " + tr(tImStoreNotAvailable)
		}
		if store == m.cfg.SecretStore() {
			return "[" + text + "]"
		}
		return text
	}
	line := tr(tDefaultStoreRow) + "  " + option(config.CredentialTypeVault, storageVault) + "  " +
		option(config.CredentialTypeKeyring, storageKeyring)
	if m.storeFocused() {
		return selectionMark() + " " + line
	}
	return line
}

func (m *Model) hitDefaultStore(y, rows int) {
	m.addHit(0, y, m.listWidth(), y+rows, func() tea.Cmd {
		if m.section != sectionDefaults || m.screen != screenList || m.list.Searching() {
			return nil
		}
		m.leaveDetail()
		m.storeFocus = true
		return m.switchDefaultStore()
	})
}
