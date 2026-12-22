package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// foldedSecrets is a system keyring that does not tell upper and lower case apart.
type foldedSecrets struct{ *fakeSecrets }

func (f foldedSecrets) Set(credential, role, value string) error {
	return f.fakeSecrets.Set(strings.ToLower(credential), role, value)
}

func (f foldedSecrets) Delete(credential, role string) ([]secret.Source, error) {
	return f.fakeSecrets.Delete(strings.ToLower(credential), role)
}

func (f foldedSecrets) StoreValue(ctx context.Context, credential, role string) (string, secret.StoreState) {
	return f.fakeSecrets.StoreValue(ctx, strings.ToLower(credential), role)
}

func (w renameWorld) foldedService() (*Service, *fakeSecrets) {
	keys := newFakeSecrets()
	keys.entries["mail-key.api-key"] = "syn-mail"
	svc := w.keyringService(keys)
	svc.secrets = foldedSecrets{keys}
	return svc, keys
}

func wantClash(t *testing.T, err error, other string) {
	t.Helper()
	var clash *EnvNameTakenError
	if !errors.As(err, &clash) || clash.Other != other {
		t.Errorf("error = %v, want a clash with %q", err, other)
	}
}

func TestANewNameThatSharesAVariableIsRefused(t *testing.T) {
	for _, kind := range []string{config.CredentialTypeKeyring, config.CredentialTypeEnv} {
		f := newCredentialFixture(t)
		_, err := f.svc.CreateCredential(f.cfg, f.rev, f.newCredential("wiki", "Reader", kind))
		wantClash(t, err, "reader")
		if !IsInputError(err) || len(f.secrets.entries) != 0 {
			t.Errorf("%s: input error = %v, keyring = %v", kind, IsInputError(err), f.secrets.entries)
		}
	}
	f := newCredentialFixture(t)
	edited := f.cfg.Clone()
	if err := edited.SetCredential("Reader", config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.SaveConfig(f.cfg, edited, f.rev)
	wantClash(t, err, "reader")
	_, err = f.svc.SavePayload(PayloadSave{Previous: f.cfg, Base: f.rev, Candidate: edited, Name: "Reader"})
	wantClash(t, err, "reader")
	_, err = BuildConnectionCandidate(f.cfg, ConnectionDraft{Provider: "wiki", Service: "site", NewService: true,
		BaseURL: "https://site.example.test", Credential: "Reader", NewCredential: true,
		Storage: config.CredentialTypeKeyring}, StageCredential)
	wantClash(t, err, "reader")
}

func TestDifferentNameAndRolePairsCanShareAVariable(t *testing.T) {
	cfg := config.New()
	if err := cfg.SetCredential("a", config.Credential{Forward: true, Fields: []string{"b_c"}}); err != nil {
		t.Fatal(err)
	}
	wantClash(t, envNameClash(cfg, "a-b", config.Credential{Forward: true, Fields: []string{"c"}}), "a")
	if err := envNameClash(cfg, "a-b", config.Credential{Forward: true, Fields: []string{"d"}}); err != nil {
		t.Errorf("unrelated field: %v", err)
	}
}

func TestRenameRefusesANameThatSharesAVariable(t *testing.T) {
	w := newRenameWorld(t)
	svc := w.keyringService(newFakeSecrets())
	_, err := svc.PlanRename(RenameCredential, "mail-key", "Vault_Reader", true)
	wantClash(t, err, "vault-reader")
}

func TestARenameInCaseOnlyKeepsTheSecret(t *testing.T) {
	for _, mode := range []string{"rename", "finish", "revert"} {
		w := newRenameWorld(t)
		svc, keys := w.foldedService()
		if mode != "rename" {
			stopBeforeCommit(t, svc, "mail-key", "Mail-Key")
		}
		plan, err := svc.PlanRename(RenameCredential, "mail-key", "Mail-Key", true)
		if mode == "revert" {
			plan, err = svc.PlanRevertRename("mail-key", "Mail-Key", true)
		}
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if _, err := svc.Rename(context.Background(), plan); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if keys.entries["mail-key.api-key"] != "syn-mail" {
			t.Errorf("%s: keyring = %v, the secret is gone", mode, keys.entries)
		}
	}
}

func TestExistingNamesThatDifferInCaseLoadAndKeepTheirSharedKey(t *testing.T) {
	w := newRenameWorld(t)
	store := config.NewStore(w.path, setupCatalog{})
	cfg := w.load(t)
	if err := cfg.SetCredential("Mail-Key", config.Credential{Type: config.CredentialTypeKeyring}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	w.load(t)
	svc, keys := w.foldedService()
	plan, err := svc.PlanRename(RenameCredential, "Mail-Key", "other", true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Rename(context.Background(), plan)
	if err != nil || len(res.Warnings) != 1 {
		t.Fatalf("Rename() = %+v, %v", res, err)
	}
	if keys.entries["mail-key.api-key"] != "syn-mail" {
		t.Errorf("keyring = %v, the other credential's secret is gone", keys.entries)
	}
}

const twinImport = `format: qatlas-config-export
format_version: 1
credentials:
    one-key:
        type: keyring
    One_Key:
        type: keyring
`

func TestImportRefusesNamesThatShareAVariable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "export.yaml")
	if err := os.WriteFile(file, []byte(twinImport), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"within the file":    "",
		"against the target": "version: 4\ncredentials:\n    one.key:\n        type: keyring\n",
	} {
		w := newTransferWorld(t, target)
		if _, err := w.svc.PlanImport(file, ImportModeMerge); err == nil ||
			!strings.Contains(err.Error(), "too close to") {
			t.Errorf("%s: PlanImport() = %v, want a refusal", name, err)
		}
	}
	for _, mode := range []ImportMode{ImportModeMerge, ImportModeOverwrite} {
		w := newTransferWorld(t, strings.Replace(twinImport, "format: qatlas-config-export\nformat_version: 1", "version: 4", 1))
		if _, err := w.svc.ApplyImport(mustPlan(t, w, file, mode)); err != nil {
			t.Errorf("%s over the same names: %v", mode, err)
		}
	}
}
