//go:build linux || darwin

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
)

// 'ctrl+l' on a vault with the X25519 key that a vault process holds, as after an update with a handover,
// moves the vault to a post-quantum key, locks that process, which cannot prove the new key, starts one
// with the new key and says so.
func TestCtrlLUnlockReplacesTheProcessOfTheEarlierKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	runtimeDir, err := os.MkdirTemp("", "qv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	vaultDir := vault.New(dir).Dir()
	held, err := vault.OpenWithKey(vaultDir, vaultproctest.CopyEarlierVault(t, vaultDir))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := held.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(vaultDir, snap, vaultproc.ServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })

	locked, _ := newVaultResolver(t, dir)
	m, err := buildModel(store, nil, locked, nil)
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	withStartableVaultProcess(t)
	unlockWithCtrlL(t, m, vaultproctest.EarlierPassphrase)
	if m.fail != "" || !strings.Contains(m.status, "Locked the vault process (pid "+strconv.Itoa(os.Getpid())+")") {
		t.Fatalf("after the unlock: fail %q, status %q", m.fail, m.status)
	}
	client, err := vaultproc.ProcessClientOf(m.secrets.Vault())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status() of the process with the new key = %v", err)
	}
}
