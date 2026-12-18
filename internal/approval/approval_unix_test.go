//go:build linux || darwin

package approval

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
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
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return client
}

// serveRefusing listens at the channel of v's vault process as one does once an update replaced its
// program, refusing every client.
func serveRefusing(t *testing.T, v *vault.Vault) {
	t.Helper()
	runtimeDir(t)
	vaultproctest.Refuse(t, v.Dir())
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
	if _, warning, err := Approve(ctx, cfg, v, nil); err != nil || warning != "" {
		t.Fatalf("Approve() = %q, %v", warning, err)
	}
	if value, found, err := client.Get(ctx, "reader", "token", read); err != nil || !found || value != "synthetic-reader" {
		t.Fatalf("Get() after Approve() = %v, %v", found, err)
	}
	if _, _, err := Revoke(ctx, v, []string{"wiki-read"}); err != nil {
		t.Fatal(err)
	}
	if err := client.Check(ctx, read); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Errorf("Check() after Revoke() = %v, want vault.ErrApprovalRequired", err)
	}
}

// A vault process that cannot take the approvals is a warning naming the way out, never a failure of the
// approval itself and never carrying a secret.
func TestApproveWarnsWhenTheVaultProcessRefuses(t *testing.T) {
	cfg, v := fixture(t)
	serveRefusing(t, v)
	approved, warning, err := Approve(context.Background(), cfg, v, nil)
	if err != nil || len(approved) != 2 {
		t.Fatalf("Approve() = %v, %v", approved, err)
	}
	if !strings.Contains(warning, "vault process") || !strings.Contains(warning, "kill") ||
		strings.Contains(warning, "synthetic-") || strings.Contains(warning, passphrase) {
		t.Errorf("Approve() warning = %q, want the remedy and no secret", warning)
	}
}

// More approvals than one request to the vault process holds are a warning that names the cause and the step
// that hands them over.
func TestSyncTellsTooManyApprovals(t *testing.T) {
	cfg, v := fixture(t)
	serve(t, v)
	var scopes []vault.Scope
	for i := range 520 {
		scope := scopeOf(t, cfg, "wiki-read")
		scope.Connection = fmt.Sprintf("wiki-%055d", i)
		scopes = append(scopes, scope)
	}
	if err := v.Approve(scopes); err != nil {
		t.Fatal(err)
	}
	warning := Sync(context.Background(), v)
	for _, want := range []string{"the 520 connections do not fit into one request", "64 KiB",
		"run 'qconnect vault lock', then 'qconnect vault unlock'"} {
		if !strings.Contains(warning, want) {
			t.Errorf("Sync() = %q, want %q", warning, want)
		}
	}
}
