//go:build linux || darwin

package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// firstVaultWithProcess sets up the first vault of a new editor, with a runtime directory of its own.
func firstVaultWithProcess(t *testing.T) (*Model, string) {
	t.Helper()
	runtimeDir, err := os.MkdirTemp("", "qv")
	mustNoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := startFirst(t, dir)
	pump(t, m, "enter")
	typeFirstPassphrase(t, m)
	if m.fail != "" {
		t.Fatalf("setting up the vault reported %q", m.fail)
	}
	if m.wizard == nil || m.wizard.step != stepProvider {
		t.Errorf("the guided setup is not offered: screen %v", m.screen)
	}
	if m.vaultBusy || m.busy != "" {
		t.Errorf("still busy after the hand-off: %v %q", m.vaultBusy, m.busy)
	}
	return m, dir
}

func TestFirstVaultIsHandedToAVaultProcess(t *testing.T) {
	withStartableVaultProcess(t)
	m, dir := firstVaultWithProcess(t)
	client, err := vaultproc.ProcessClientOf(vault.New(dir))
	mustNoError(t, err)
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() = %v, want the vault open for calls", err)
	}
	if m.vaultSeenPID != status.PID {
		t.Errorf("the window follows process %d, want %d", m.vaultSeenPID, status.PID)
	}
}

func TestFirstVaultWithoutAVaultProcessWarns(t *testing.T) {
	start := startVaultProcessFn
	t.Cleanup(func() { startVaultProcessFn = start })
	startVaultProcessFn = func(context.Context, string, vault.Snapshot, *vaultproc.Client) (vaultproc.Status, error) {
		return vaultproc.Status{}, errors.New("no process today")
	}
	m, _ := firstVaultWithProcess(t)
	if !strings.Contains(m.said(), "no process today") {
		t.Errorf("status = %q, want the warning", m.said())
	}
}
