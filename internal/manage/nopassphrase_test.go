package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// writtenValue is what a refused write would have stored.
const writtenValue = "synthetic-new"

// Migrating the configuration goes on beside a vault without a passphrase, neither writes nor copies its
// plaintext, and setting the passphrase then records the ids the migration could not.
func TestMigrateSchemaBesideAVaultWithoutAPassphrase(t *testing.T) {
	w := newMigrateWorld(t, vault.StateAbsent)
	vaulttest.Unencrypted(t, w.dir, vaulttest.Secret{Credential: "vault-reader", Role: "key-id", Value: "synthetic-id"})
	before := files(t, w.v.Dir())
	m, err := w.service().MigrateSchema()
	if err != nil || m == nil || m.VaultIDs != 0 || m.Pending || len(m.VaultCopies) != 0 {
		t.Fatalf("MigrateSchema() = %+v, %v, want the configuration alone", m, err)
	}
	if after := files(t, w.v.Dir()); after["secrets.json"] != before["secrets.json"] {
		t.Error("the migration changed secrets.json")
	}
	for name, data := range files(t, w.dir) {
		if strings.Contains(data, "synthetic-id") && filepath.Base(name) != "secrets.json" {
			t.Errorf("%s holds a copy of the secret", name)
		}
	}
	wantIDRecordedOnEncrypt(t, w)
}

// wantIDRecordedOnEncrypt sets the missing passphrase and checks that the entry then has its credential's id.
func wantIDRecordedOnEncrypt(t *testing.T, w migrateWorld) {
	t.Helper()
	if err := w.v.Encrypt(migratePassphrase); err != nil {
		t.Fatal(err)
	}
	load := func() (*config.Config, error) { return config.Load(w.path, setupCatalog{}) }
	if res := ApproveOnEncrypt(context.Background(), grantedProof(t), w.v, load); res.ConfigErr != nil || res.ApproveErr != nil {
		t.Fatalf("ApproveOnEncrypt() = %+v", res)
	}
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if got := vaultCredentialID(t, w.dir); got == "" || got != cfg.Credentials["vault-reader"].ID {
		t.Errorf("credential id = %q, want %q", got, cfg.Credentials["vault-reader"].ID)
	}
}

// vaultAccesses are the managing actions that need the vault; plain is an export with secrets.
func vaultAccesses(plain string) map[string]func(t *testing.T, w *importWorld) error {
	never := asking("offered")
	return map[string]func(t *testing.T, w *importWorld) error{
		"import with secrets": func(t *testing.T, w *importWorld) error {
			plan, err := w.svc.PlanImportFile(ImportSource{Path: plain}, ImportModeOverwrite, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = w.svc.ApplyImportWith(grantedProof(t), plan, ImportOptions{SecretStore: config.CredentialTypeVault, Offer: never})
			return err
		},
		"export with secrets": func(t *testing.T, w *importWorld) error {
			out := filepath.Join(t.TempDir(), "out.yaml")
			_, err := w.svc.ExportConfigWithSecrets(grantedProof(t), ExportSelection{All: true}, out, SecretExport{ExportPassphrase: asking(secExportP), VaultPassphrase: never})
			if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
				t.Error("an export file was written")
			}
			return err
		},
		"set secret": func(t *testing.T, w *importWorld) error {
			cfg := w.load()
			_, err := w.svc.SetSecret(context.Background(), grantedProof(t), cfg, SecretWrite{Name: "spare-key",
				Entry: cfg.Credentials["spare-key"], Role: "api-key", Value: writtenValue, Offer: never})

			return err
		},
		"delete secret": func(t *testing.T, w *importWorld) error {
			cfg := w.load()
			_, err := w.svc.DeleteSecret(context.Background(), grantedProof(t), cfg, SecretWrite{Name: "spare-key",
				Entry: cfg.Credentials["spare-key"], Role: "api-key"})
			return err
		},
		"commit secrets": func(t *testing.T, w *importWorld) error {
			cfg, rev, err := w.svc.Load()
			if err != nil {
				t.Fatal(err)
			}
			const role = "api-key"
			err = w.svc.CommitSecrets(grantedProof(t), cfg, rev, "spare-key", true, []string{role}, map[string]string{role: writtenValue}, never)
			return err
		},
		"plan a credential rename": func(t *testing.T, w *importWorld) error {
			_, err := w.svc.PlanRename(RenameCredential, "spare-key", "renamed-key", true)
			return err
		},
		"held in vault": func(t *testing.T, w *importWorld) error {
			_, err := HeldInVault(w.load(), w.v, "spare-key")
			return err
		},
		"credential leftovers": func(t *testing.T, w *importWorld) error {
			_, err := CredentialLeftovers(w.load(), w.v)
			return err
		},
	}
}

// Whatever would read or write the vault fails with ErrNoPassphrase and changes neither the vault, the
// configuration nor the keyring. None of it says that a secret is missing.
func TestVaultWithoutAPassphraseRefusesManaging(t *testing.T) {
	for name, act := range vaultAccesses(plainSecretsExport(t)) {
		t.Run(name, func(t *testing.T) {
			w := newImportWorld(t, transferSource)
			w.sec.entries["mail-key.api-key"] = secOldKeyring
			vaulttest.Unencrypted(t, w.dir, vaulttest.Secret{Credential: "spare-key", Role: "api-key", Value: secOldVault})
			vaultBefore, cfgBefore := treeOf(t, w.v.Dir()), string(w.raw())
			err := act(t, w)
			if !errors.Is(err, vault.ErrNoPassphrase) || strings.Contains(err.Error(), secOldVault) {
				t.Errorf("err = %v, want ErrNoPassphrase without a value", err)
			}
			after := treeOf(t, w.v.Dir())
			for path, data := range vaultBefore {
				if after[path] != data {
					t.Errorf("%s changed", path)
				}
			}
			for path, data := range after {
				if strings.Contains(data, writtenValue) || strings.Contains(data, secVault) {
					t.Errorf("%s holds a new secret in plaintext", path)
				}
			}
			if string(w.raw()) != cfgBefore || len(w.sec.entries) != 1 {
				t.Error("the configuration or the keyring changed")
			}
		})
	}
}

// Importing without secrets, renaming a connection and storing in the keyring need no vault and go on.
func TestVaultWithoutAPassphraseLeavesOtherWorkAlone(t *testing.T) {
	w := newImportWorld(t, transferSource)
	vaulttest.Unencrypted(t, w.dir, vaulttest.Secret{Credential: "spare-key", Role: "api-key", Value: secOldVault})
	cfg := w.load()
	if _, err := w.svc.SetSecret(context.Background(), grantedProof(t), cfg, SecretWrite{Name: "mail-key", Entry: cfg.Credentials["mail-key"],
		Role: "api-key", Value: writtenValue}); err != nil {
		t.Errorf("SetSecret() of a keyring credential = %v", err)
	}
	plan, err := w.svc.PlanRename(RenameConnection, "mail", "post", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Rename(context.Background(), grantedProof(t), plan); err != nil {
		t.Errorf("Rename() of a connection = %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.v.Dir(), "secrets.json")); err != nil {
		t.Errorf("secrets.json = %v, want it kept", err)
	}
}
