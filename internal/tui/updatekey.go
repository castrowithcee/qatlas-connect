package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// updateKey handles one key press; fits says that the frame drawn last fits the screen. A key of a selection of
// text comes first, then what stands over the screen, the keys that act on every screen, and the screen itself.
func (m *Model) updateKey(msg tea.KeyPressMsg, fits bool) tea.Cmd {
	if text, copied := m.selection.CopyKey(msg); copied {
		return m.copyText(text)
	}
	m.selection.Clear()
	msg = legacyKey(msg)
	if m.menu != nil && !m.terminalTooSmall() {
		if keyIs(msg, actForceQuit) {
			return m.interrupt()
		}
		return m.updateMenu(msg)
	}
	if !fits && m.activeScreenTooSmall() {
		return m.updateTooSmall(msg)
	}
	// Every key is activity for this window's admin session, whichever screen it lands on; the dialog
	// that starts one runs its own check on "enter" instead, never through this.
	m.touchAdminSessionIfActive()
	if m.keyCapture() {
		if !keyIs(msg, actForceQuit) {
			return m.captureKey(msg)
		}
		// ctrl+c ends the editor there too, so it ends the capture first and then acts as usual.
		m.endKeyCapture()
	}
	if m.modal != nil {
		return m.modalPress(msg)
	}
	if cmd, done := m.updateEverywhere(msg); done {
		return cmd
	}
	cmd := m.updateScreen(msg)
	// Whatever a key changed, the profile row shows what the ticks now are.
	if m.screen == screenForm {
		m.syncProfile()
	}
	return cmd
}

// updateTooSmall handles a key while the screen does not fit the terminal: only the ways out act.
func (m *Model) updateTooSmall(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case keyIs(msg, actForceQuit):
		return m.interrupt()
	case keyIs(msg, actQuit):
		// q is a letter in a form, so it quits only where nothing typed can be lost.
		if m.screen == screenNav || m.screen == screenList || m.screen == screenLogs {
			return m.quit()
		}
	case keyIs(msg, actBack):
		if m.modal != nil {
			return m.modalKey(msg)
		}
		// Leaving is what makes this a notice instead of a trap: a screen too large for the
		// terminal must not be the only way out of the editor.
		return m.leaveScreen()
	}
	return nil
}

// updateEverywhere handles the keys that mean the same on every screen, and those of an open filter bar, and
// reports whether msg was one.
func (m *Model) updateEverywhere(msg tea.KeyPressMsg) (cmd tea.Cmd, done bool) {
	switch {
	case keyIs(msg, actLock) && m.vaultLockKeyAllowed():
		// 'ctrl+l' is global, ahead of every screen's own keys (see vaultheader.go): it never reaches a
		// screen that already asks its own question, and is a no-op while vaultBusy, so it can never step on
		// a passphrase dialog, a confirmation, or vault work already running.
		return m.handleVaultLockKey(), true
	case m.quitPressed(msg):
		return m.interrupt(), true
	case m.barOpen() && !m.actionsPressed(msg) && !m.helpF9Pressed(msg):
		return m.updateOpenBar(msg), true
	case m.openOverlayKey(msg):
		return nil, true
	case m.infoPressed(msg) && m.openInfo():
		return nil, true
	case keyIs(msg, actMenu) && m.menuReachable():
		m.openMenu((*kittui.PathNav).OpenOverview)
		return nil, true
	case keyIs(msg, actCopy) && (m.letterReachable() || m.copyableFocused()):
		// Like the other letters, c is text wherever text is typed.
		cmd = m.copyCurrent()
		return cmd, cmd != nil
	}
	return nil, false
}

// updateScreen gives a key to the current screen.
func (m *Model) updateScreen(msg tea.KeyPressMsg) tea.Cmd {
	switch m.screen {
	case screenNav:
		return m.updateNav(msg)
	case screenList:
		return m.updateList(msg)
	case screenForm:
		return m.formKey(msg)
	case screenConfirm:
		return m.updateConfirm(msg)
	case screenSummary:
		return m.updateSummary(msg)
	case screenTargets:
		return m.updateTargets(msg)
	case screenPaths:
		return m.updatePaths(msg)
	case screenLogs:
		return m.updateLogs(msg)
	case screenLogDetail:
		return m.updateLogDetail(msg)
	case screenFindings:
		return m.updateFindings(msg)
	case screenSelftest:
		return m.updateSelftest(msg)
	case screenTransfer:
		return m.updateTransfer(msg)
	}
	return nil
}

// quitPressed reports whether the key press ends the editor: ctrl+c, but not while a field takes text, which
// the key then never ends. A dialog that waits for what it started takes none, so nothing that hangs there
// traps the person.
func (m *Model) quitPressed(msg tea.KeyPressMsg) bool {
	focus := m.actionFocus()
	if focus == kittui.InputText && m.modal != nil && m.modal == m.question && m.busy != "" {
		focus = kittui.InputNavigation
	}
	return keymap.Is(msg, actForceQuit, focus)
}
