//go:build linux || darwin

package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
)

// processWorld is an import world with an unlocked vault and a vault process that serves it, started before
// any of the changes a test makes.
type processWorld struct {
	*importWorld
	client *vaultproc.Client
}

func newProcessWorld(t *testing.T) processWorld {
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

	w := processWorld{importWorld: newImportWorld(t, overwriteTarget)}
	for credential, value := range map[string]string{"mail-key": secOldVault, "spare-key": secOldKeyring} {
		if err := w.v.Set(credential, "api-key", value, asking(approvalPassphrase)); err != nil {
			t.Fatal(err)
		}
	}
	// The ids the file is written with are the ones every later step must keep.
	if err := w.store.Save(w.load()); err != nil {
		t.Fatal(err)
	}
	w.serve(t)
	return w
}

// use makes v the vault of the test and of the service's secrets.
func (w processWorld) use(v *vault.Vault) { w.v, w.sec.v = v, v }

// serve unlocks the vault and starts a vault process with what it holds now.
func (w *processWorld) serve(t *testing.T) {
	t.Helper()
	v := vault.New(w.dir)
	if _, err := v.Unlock(approvalPassphrase); err != nil {
		t.Fatal(err)
	}
	w.use(v)
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{Tokens: true, Execute: vaultproctest.HandOut})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	if w.client, err = vaultproc.ProcessClientOf(v); err != nil {
		t.Fatal(err)
	}
}

func (w processWorld) scope(t *testing.T, connection string) vault.Scope {
	t.Helper()
	resolved, err := w.load().Resolve(connection, "")
	if err != nil {
		t.Fatal(err)
	}
	return secret.ScopeOf(resolved)
}

// want fails unless the process uses value for connection, "" for no stored secret.
func (w processWorld) want(t *testing.T, connection, value string) {
	t.Helper()
	scope := w.scope(t, connection)
	got, found, err := vaultproctest.Secret(context.Background(), w.client, scope.Credential, "api-key", scope)
	if err != nil || found != (value != "") || got != value {
		t.Fatalf("the secret through %s = %q, %v, %v, want %q", connection, got, found, err, value)
	}
}

func (w processWorld) wantUnapproved(t *testing.T, connection string) {
	t.Helper()
	scope := w.scope(t, connection)
	got, _, err := vaultproctest.Secret(context.Background(), w.client, scope.Credential, "api-key", scope)
	if !errors.Is(err, vault.ErrApprovalRequired) || got != "" {
		t.Fatalf("the secret through %s = %q, %v, want ErrApprovalRequired", connection, got, err)
	}
}

func (w processWorld) approve(t *testing.T, names ...string) {
	t.Helper()
	if _, err := approval.Approve(w.load(), w.v, names); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
}

func (w processWorld) write(name, value string) SecretWrite {
	return SecretWrite{Name: name, Entry: w.load().Credentials[name], Role: "api-key", Value: value,
		Approval: ApprovalNone}
}

// Whatever the management core changes holds in a running vault process at the next call.
func TestManagementChangesReachTheRunningVaultProcess(t *testing.T) {
	w := newProcessWorld(t)
	ctx := context.Background()

	w.wantUnapproved(t, "mail")
	w.approve(t, "mail")
	w.want(t, "mail", secOldVault)
	if _, err := approval.Revoke(w.v, []string{"mail"}); err != nil {
		t.Fatal(err)
	}
	w.wantUnapproved(t, "mail")
	w.approve(t, "mail", "spare")

	if _, err := w.svc.SetSecret(context.Background(), grantedProof(t), w.load(), w.write("mail-key", "synthetic-changed")); err != nil {
		t.Fatal(err)
	}
	w.want(t, "mail", "synthetic-changed")
	if _, err := w.svc.DeleteSecret(ctx, grantedProof(t), w.load(), w.write("spare-key", "")); err != nil {
		t.Fatal(err)
	}
	w.want(t, "spare", "")

	createInProcess(t, w)
	renameInProcess(t, w)
	importInProcess(t, w)
}

func createInProcess(t *testing.T, w processWorld) {
	t.Helper()
	cfg, rev, err := w.svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateCredential(grantedProof(t), cfg, rev, NewCredential{Name: "fresh-key", Provider: "mail",
		Type: config.CredentialTypeVault, Secrets: map[string]string{"api-key": "fresh"}}); err != nil {
		t.Fatal(err)
	}
	names, err := w.client.Names(context.Background())
	if _, ok := names.Entries["fresh-key"]; err != nil || !ok {
		t.Fatalf("Names() after the credential was created = %+v, %v", names.Entries, err)
	}
}

func renameInProcess(t *testing.T, w processWorld) {
	t.Helper()
	plan, err := w.svc.PlanRename(RenameCredential, "mail-key", "post-key", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Rename(context.Background(), grantedProof(t), plan); err != nil {
		t.Fatal(err)
	}
	w.want(t, "mail", "synthetic-changed")
	names, err := w.client.Names(context.Background())
	if _, former := names.Entries["mail-key"]; err != nil || former {
		t.Fatalf("Names() after the rename = %+v, %v, want the former name gone", names.Entries, err)
	}
}

func importInProcess(t *testing.T, w processWorld) {
	t.Helper()
	// The import file names the credential as it was before the rename, so it brings it anew.
	file := filepath.Join(t.TempDir(), "overwrite.yaml")
	if err := os.WriteFile(file, []byte(overwriteFile), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := w.svc.PlanImportFile(ImportSource{Path: file}, ImportModeOverwrite, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault}); err != nil {
		t.Fatal(err)
	}
	w.wantUnapproved(t, "mail")
	w.approve(t, "mail")
	w.want(t, "mail", secNewMail)
}

// An agent token approves through the running process, which serves what it approved at once.
func TestAgentTokenReachesTheRunningVaultProcess(t *testing.T) {
	w := newProcessWorld(t)
	// The connection the token takes as its model.
	w.approve(t, "mail")
	token, err := w.v.CreateToken("agent", []string{"mail"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.wantUnapproved(t, "mail-extra")
	result, _, err := w.client.ApproveWithToken(context.Background(), token.Value,
		[]vault.Scope{w.scope(t, "mail"), w.scope(t, "mail-extra")}, nil, nil, nil)
	if err != nil || len(result.Changes) != 1 || !result.Changes[0].Approved {
		t.Fatalf("ApproveWithToken() = %+v, %v", result, err)
	}
	w.want(t, "mail-extra", secOldVault)
}

// A secret stored while the vault is locked is served once the vault is unlocked again.
func TestASecretStoredWhileLockedIsServedAfterTheUnlock(t *testing.T) {
	w := newProcessWorld(t)
	ctx := context.Background()
	w.approve(t, "mail")
	w.want(t, "mail", secOldVault)

	if err := w.client.Lock(ctx); err != nil {
		t.Fatalf("Lock() = %v", err)
	}
	w.use(vault.New(w.dir))
	if _, err := w.svc.SetSecret(context.Background(), grantedProof(t), w.load(), w.write("mail-key", "synthetic-queued")); err != nil {
		t.Fatalf("SetSecret() on the locked vault = %v", err)
	}
	if state, err := w.v.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("State() = %v, %v, want still locked", state, err)
	}

	w.serve(t)
	w.want(t, "mail", "synthetic-queued")
}
