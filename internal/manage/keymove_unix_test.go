//go:build linux || darwin

package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
)

// An admin unlock that moves the vault to a post-quantum key replaces the vault process that held the X25519
// key: it is locked, and one with the new key is started for the service's configuration. A process of the
// new key is left alone.
func TestFollowKeyMoveReplacesTheProcessOfTheEarlierKey(t *testing.T) {
	base := ""
	if runtime.GOOS == "darwin" {
		base = "/tmp"
	}
	runtimeDir, err := os.MkdirTemp(base, "qm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	f := newFixture(t)
	dir := filepath.Dir(f.path)
	v := vault.New(dir)
	held, err := vault.OpenWithKey(v.Dir(), vaultproctest.CopyEarlierVault(t, v.Dir()))
	if err != nil {
		t.Fatal(err)
	}
	serveSnapshot(t, held)
	if _, err := v.Unlock(vaultproctest.EarlierPassphrase); err != nil {
		t.Fatal(err)
	}
	f.secrets.vault = v
	f.svc = New(f.store, f.secrets, connlog.SurfaceTUI, f.red).WithVaultProcessSupport(true)

	var startedFor string
	original := startVaultProcess
	t.Cleanup(func() { startVaultProcess = original })
	startVaultProcess = func(ctx context.Context, configPath string, snap vault.Snapshot,
		client *vaultproc.Client) (vaultproc.Status, error) {
		startedFor = configPath
		serveSnapshotOf(t, v.Dir(), snap)
		return client.Status(ctx)
	}

	pid := strconv.Itoa(os.Getpid())
	notice := f.svc.FollowKeyMove(context.Background())
	if !strings.Contains(notice, "locked the vault process (pid "+pid+")") ||
		!strings.Contains(notice, "unlocked in a new one (pid "+pid+")") || startedFor != f.svc.Path() {
		t.Fatalf("FollowKeyMove() = %q, started for %q", notice, startedFor)
	}
	if notice := f.svc.FollowKeyMove(context.Background()); notice != "" {
		t.Fatalf("FollowKeyMove() with a process of the new key = %q, want nothing done", notice)
	}
}

// The vault of a first setup is handed to a vault process, and a failed start is
// a warning with the way out.
func TestHandOverNewVaultStartsAProcess(t *testing.T) {
	runtimeDir, err := os.MkdirTemp("/tmp", "qm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	f := newFixture(t)
	v := vault.New(filepath.Dir(f.path))
	if _, err := CreateVault(v, "synthetic-passphrase"); err != nil {
		t.Fatal(err)
	}
	f.secrets.vault = v
	f.svc = New(f.store, f.secrets, connlog.SurfaceWeb, f.red).WithVaultProcessSupport(true)
	original := startVaultProcess
	t.Cleanup(func() { startVaultProcess = original })

	startVaultProcess = func(context.Context, string, vault.Snapshot, *vaultproc.Client) (vaultproc.Status, error) {
		return vaultproc.Status{}, errors.New("no process today")
	}
	if got := f.svc.HandOverNewVault(context.Background()); !strings.HasPrefix(got, "warning: ") ||
		!strings.Contains(got, "no process today") || !strings.Contains(got, "qconnect vault unlock") {
		t.Fatalf("HandOverNewVault() without a process = %q", got)
	}

	startedFor := ""
	startVaultProcess = func(ctx context.Context, configPath string, snap vault.Snapshot,
		client *vaultproc.Client) (vaultproc.Status, error) {
		startedFor = configPath
		serveSnapshotOf(t, v.Dir(), snap)
		return client.Status(ctx)
	}
	if got := f.svc.HandOverNewVault(context.Background()); got != "" || startedFor != f.svc.Path() {
		t.Fatalf("HandOverNewVault() = %q, started for %q", got, startedFor)
	}
	client, err := vaultproc.ProcessClientOf(vault.New(filepath.Dir(f.path)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status() = %v, want the vault open for calls", err)
	}
	if got := f.svc.WithVaultProcessSupport(false).HandOverNewVault(context.Background()); got != "" {
		t.Fatalf("HandOverNewVault() without vault processes = %q", got)
	}
}

// serveSnapshot serves what v holds from this test process.
func serveSnapshot(t *testing.T, v *vault.Vault) {
	t.Helper()
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	serveSnapshotOf(t, v.Dir(), snap)
}

func serveSnapshotOf(t *testing.T, vaultDir string, snap vault.Snapshot) {
	t.Helper()
	server, err := vaultproc.NewServer(vaultDir, snap, vaultproc.ServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
}
