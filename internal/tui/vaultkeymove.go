package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// processEndedTexts are the status texts for each vault process ended or locked before the hand-off msg
// reports.
func processEndedTexts(msg vaultProcessStartedMsg) []string {
	var ended []string
	if msg.ended > 0 {
		ended = append(ended, tr(tVaultProcessEnded, msg.ended))
	}
	if msg.rekeyed > 0 {
		ended = append(ended, tr(tVaultProcessRekeyed, msg.rekeyed))
	}
	return ended
}

// followKeyMove replaces, after the admin passphrase unlocked the vault in this window, the vault process that
// still holds the key from before the unlock moved the vault to a post-quantum key (see
// manage.Service.ReplaceEarlierKeyProcess), as a command: it is a socket round trip and may start a process. It
// reports as startVaultProcess does, and not at all where no process was replaced.
func (m *Model) followKeyMove() tea.Cmd {
	if m.svc == nil {
		return nil
	}
	svc := m.svc
	return func() tea.Msg {
		ended, status, err := svc.ReplaceEarlierKeyProcess(context.Background())
		if ended == 0 && err == nil {
			return nil
		}
		return vaultProcessStartedMsg{err: err, pid: status.PID, rekeyed: ended}
	}
}
