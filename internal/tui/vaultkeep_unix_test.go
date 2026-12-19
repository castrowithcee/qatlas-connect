//go:build linux || darwin

package tui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// Saving the settings with keeping unlocked turned off locks the vault process, which runs without limits,
// and says so.
func TestTurningKeepUnlockedOffInTheWindowLocksTheVaultProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(t.TempDir(), "qconnect")
	m, _ := newEncryptedVaultModel(t, dir, "hunter2", true)
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	mustNoError(t, m.secrets.Vault().SetSettings(settings))
	_, client := serveVaultProcess(t, dir, "hunter2")

	shown := settings
	m.settingsShown = &shown
	settings.KeepUnlocked = false
	m.writeVaultSettings(settings)
	if m.fail != "" {
		t.Fatalf("saving reported %q", m.fail)
	}
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() after turning it off = %v, want the vault process locked (status %q)", err, m.status)
	}
	if m.status == tr(tSaved) {
		t.Fatalf("status = %q, want the lock named", m.status)
	}
}
