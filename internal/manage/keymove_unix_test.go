//go:build linux || darwin

package manage

import (
	"context"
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
