package tui

import tea "charm.land/bubbletea/v2"

// quitBlocker names the wait for the write or installation in flight, if any. Every background write is
// entered here, so that no way out of the editor cuts it off.
func (m *Model) quitBlocker() (textID, bool) {
	switch {
	case m.updating:
		return tQuitWaitUpdate, true
	case m.payloadSaving, m.wizard != nil && m.wizard.saving, m.writes > 0:
		return tQuitWaitSave, true
	case m.recovery != nil:
		return tQuitWaitRecovery, true
	case m.startOver != nil && (m.startOver.step == startOverDone || m.startOver.step == startOverCopies):
		return tQuitWaitStartOver, true
	}
	return "", false
}

// holdQuit says what quitting waits for and reports whether it has to; hint is appended to the warning.
func (m *Model) holdQuit(hint string) bool {
	id, blocked := m.quitBlocker()
	if blocked {
		m.warn(tr(id) + hint)
		m.quitNotice = m.warning
	}
	return blocked
}

// settleQuit drops the warning once nothing is waited for, so a later ctrl+c counts from the start.
func (m *Model) settleQuit() {
	if _, blocked := m.quitBlocker(); blocked {
		return
	}
	if m.quitNotice != "" && m.warning == m.quitNotice {
		m.warning = ""
	}
	m.quitNotice, m.quitArmed = "", false
}

// quit ends the editor, unless a write or installation is in flight.
func (m *Model) quit() tea.Cmd {
	if m.holdQuit("") {
		return nil
	}
	return m.exit()
}

// exit ends the editor. A running test is cancelled first, so its context never outlives the editor.
func (m *Model) exit() tea.Cmd {
	m.stopTest()
	m.closePick()
	m.quitting = true
	return tea.Quit
}

// interrupt is ctrl+c on every screen: it ends the program at once, unless that would cut off work or lose
// unsaved changes. A prompt over the form is closed first, so the question is asked, and answered, on the form.
func (m *Model) interrupt() tea.Cmd {
	if m.waitsForRun() {
		return nil
	}
	if _, blocked := m.quitBlocker(); blocked {
		// A hanging keyring must not trap the person: the second ctrl+c quits anyway.
		if m.quitArmed {
			return m.exit()
		}
		m.quitArmed = true
		m.holdQuit(tr(tQuitAnyway))
		return nil
	}
	// The prompt under it closes too; what was typed goes with it.
	m.reset, m.startOver = nil, nil
	if m.valuePick != nil && m.screen == screenForm {
		// The leave question asks for the ticks of the value picker too.
		m.suspendValuePicker()
	}
	if m.screen == screenLeave {
		m.leaveQuit = true
		return nil
	}
	if (m.wizard != nil && m.wizard.saved != "") || !m.unsaved() {
		return m.quit()
	}
	var cmd tea.Cmd
	switch m.screen {
	case screenTransfer:
	case screenForm, screenSummary, screenProviders, screenPicker, screenTargets, screenPaths:
	default:
		cmd = m.leaveScreen()
	}
	m.askLeave(true)
	return cmd
}

// waitsForRun holds ctrl+c back for a selftest, an export or an import, which no second ctrl+c overrides.
func (m *Model) waitsForRun() bool {
	switch {
	case m.st != nil && !m.st.done:
		// The scratch directory is removed only when selftest.Run has returned; quit then.
		m.endSelftest()
		m.st.quitWhenDone = true
	case m.export != nil && m.export.writing:
		// The file is being written; quitting now could leave it half done.
		m.say(tr(tQuitWaitExport))
	case m.imp != nil && m.imp.working != "":
		// The configuration and the secrets are being written; quitting now could leave them half done.
		m.say(tr(map[string]textID{"reading": tQuitWaitImportRead, "writing": tQuitWaitImportWritten}[m.imp.working]))
	default:
		return false
	}
	return true
}

// afterSelftest does what waited for the run to return: the ctrl+c that cancelled it, or the restart.
func (m *Model) afterSelftest(st *selftestState) tea.Cmd {
	if st.quitWhenDone {
		return m.interrupt()
	}
	if m.restartDue {
		return m.restartAfterUpdate(m.restartFrom, m.restartTo)
	}
	return nil
}
