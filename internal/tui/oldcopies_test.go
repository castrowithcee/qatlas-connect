package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Unlocking with the passphrase deletes the unencrypted vault copies and the editor says so.
func TestUnlockDeletesPlainCopies(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m, _ := newEncryptedVaultModel(t, dir, "hunter2", false)
	copied := filepath.Join(dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	mustNoError(t, os.MkdirAll(filepath.Dir(copied), 0o700))
	mustNoError(t, os.WriteFile(copied, []byte("synthetic"), 0o600))

	openSectionByName(t, m, sectionServices)
	pump(t, m, "ctrl+l")
	typeText(t, m, "hunter2")
	pump(t, m, "enter")

	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("the copy: %v, want it gone", err)
	}
	if !strings.Contains(m.status, "old copies of the vault deleted from backups/: 1") {
		t.Errorf("status = %q", m.status)
	}
}
