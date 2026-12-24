//go:build linux || darwin

package manage

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const refusal = "the vault process refused this program"

// serveVault serves an encrypted vault in dir from this test process, the way a detached vault process
// holds it unlocked, or with refuse a process that refuses every client.
func serveVault(t *testing.T, dir string, refuse bool) *vaultproc.Client {
	t.Helper()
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

	const passphrase = "hunter2-phrase"
	v := vault.New(dir)
	if err := v.Set("seed", "role", "seed-value-1", func(string) (string, error) { return passphrase, nil }); err != nil {
		t.Fatalf("Set() = %v", err)
	}
	v = vault.New(dir)
	if _, err := v.Unlock(passphrase); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		t.Fatal(err)
	}
	if refuse {
		vaultproctest.Refuse(t, v.Dir())
		return client
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return client
}

func processFixture(t *testing.T, refuse bool) (*fixture, *vaultproc.Client) {
	t.Helper()
	f := newFixture(t)
	dir := filepath.Dir(f.path)
	client := serveVault(t, dir, refuse)
	f.secrets.vault = vault.New(dir)
	f.svc = New(f.store, f.secrets, connlog.SurfaceTUI, f.red).WithVaultProcessSupport(true)
	return f, client
}

func TestLockVaultProcess(t *testing.T) {
	t.Run("locks", func(t *testing.T) {
		f, client := processFixture(t, false)
		if got := f.svc.LockVaultProcess(context.Background(), "", "unlock it again"); got != "the vault process was locked; unlock it again" {
			t.Errorf("LockVaultProcess() = %q", got)
		}
		if _, err := client.Status(context.Background()); err == nil {
			t.Error("the vault process still answers after it was locked")
		}
	})
	t.Run("with a reason", func(t *testing.T) {
		f, _ := processFixture(t, false)
		got := f.svc.LockVaultProcess(context.Background(), "before the vault was decrypted", "unlock it again")
		if got != "the vault process was locked before the vault was decrypted; unlock it again" {
			t.Errorf("LockVaultProcess() = %q", got)
		}
	})
	t.Run("refused is a redacted warning", func(t *testing.T) {
		f, _ := processFixture(t, true)
		f.red.Add(refusal)
		got := f.svc.LockVaultProcess(context.Background(), "before the vault was decrypted", "next")
		if !strings.HasPrefix(got, "warning: the vault process could not be locked before the vault was decrypted: ") ||
			!strings.Contains(got, "it keeps the secrets it holds until it locks itself, unless you ") {
			t.Errorf("LockVaultProcess() = %q", got)
		}
		if strings.Contains(got, refusal) || !strings.Contains(got, redact.Marker) {
			t.Errorf("LockVaultProcess() = %q, want it redacted", got)
		}
	})
	t.Run("no process", func(t *testing.T) {
		f := newFixture(t)
		dir := filepath.Dir(f.path)
		if err := vault.New(dir).Set("seed", "role", "seed-value-1", func(string) (string, error) { return "hunter2-phrase", nil }); err != nil {
			t.Fatal(err)
		}
		runtimeDir := t.TempDir()
		if err := os.Chmod(runtimeDir, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
		f.secrets.vault = vault.New(dir)
		svc := New(f.store, f.secrets, connlog.SurfaceTUI, nil).WithVaultProcessSupport(true)
		if got := svc.LockVaultProcess(context.Background(), "", "next"); got != "" {
			t.Errorf("LockVaultProcess() without a process = %q", got)
		}
	})
}
