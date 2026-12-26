//go:build linux || darwin

package approval

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
)

// serve starts a vault process for v in this test process, with what v holds now, and returns its client.
func serve(t *testing.T, v *vault.Vault) *vaultproc.Client {
	t.Helper()
	runtimeDir(t)
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{Execute: vaultproctest.HandOut})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return client
}

// runtimeDir gives the test a runtime directory of its own.
func runtimeDir(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "qa")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
}

func scopeOf(t *testing.T, cfg *config.Config, name string) vault.Scope {
	t.Helper()
	resolved, err := cfg.Resolve(name, "")
	if err != nil {
		t.Fatal(err)
	}
	return secret.ScopeOf(resolved)
}

// Approving and revoking reach a running vault process at once, the entry ids of credentials stored while
// it ran included.
func TestApprovalsReachTheVaultProcess(t *testing.T) {
	cfg, v := fixture(t)
	client := serve(t, v)
	ctx := context.Background()
	read := scopeOf(t, cfg, "wiki-read")
	if err := client.Check(ctx, read); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("Check() before Approve() = %v, want vault.ErrApprovalRequired", err)
	}
	if _, err := Approve(cfg, v, nil); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
	if value, found, err := vaultproctest.Secret(ctx, client, "reader", "token", read); err != nil || !found || value != "synthetic-reader" {
		t.Fatalf("the secret after Approve() = %v, %v", found, err)
	}
	if _, err := Revoke(v, []string{"wiki-read"}); err != nil {
		t.Fatal(err)
	}
	if err := client.Check(ctx, read); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Errorf("Check() after Revoke() = %v, want vault.ErrApprovalRequired", err)
	}
}
