package tui

// tOldCopiesDeleted says how many old vault copies were deleted.
const tOldCopiesDeleted textID = "OldCopiesDeleted"

func init() {
	textEN[tOldCopiesDeleted] = "old copies of the vault deleted from backups/: %d"
	textDE[tOldCopiesDeleted] = "alte Tresor-Kopien in backups/ gelöscht: %d"
}

// afterUpdate ends the handling of every message. One that only moves something never reaches the vault.
func (m *Model) afterUpdate(moved bool) {
	if !moved {
		m.removePlainCopies()
	}
	m.leaveGoneLogEntry()
	m.layoutWorkspace()
}

// removePlainCopies reports the unencrypted vault copies the management core deleted once the passphrase was
// set or given. It waits while a write is in flight, whose answer would replace the message.
func (m *Model) removePlainCopies() {
	if m.svc == nil || m.writes > 0 || m.vaultBusy {
		return
	}
	cleanup := m.svc.RemovePlainCopies()
	if cleanup.Deleted > 0 {
		m.addSaid("; " + tr(tOldCopiesDeleted, cleanup.Deleted))
	}
	if cleanup.Warning != "" {
		m.addWarning(warningLine(m.redactor.Apply(cleanup.Warning)))
	}
}
