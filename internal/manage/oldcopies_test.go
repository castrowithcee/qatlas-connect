package manage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const (
	plainCopy = "secrets.json-20260101T000000Z-000.bak"
	oldCopy   = "secrets.age-20260101T000000Z-000.bak"
)

// bystanders are what no cleanup may touch.
var bystanders = []string{"config.yaml-20260101T000000Z-000.bak", "config-20260101T000000Z-000.yaml",
	"secrets.json", "secrets.json.bak", "secrets.json-mine.bak", "secrets.json-20260101T000000Z-000.bak.txt",
	"my-secrets.json-20260101T000000Z-000.bak", "other.age-20260101T000000Z-000.bak"}

// seedBackups writes the named files into the backups directory beside the configuration in dir.
func seedBackups(t *testing.T, dir string, names ...string) {
	t.Helper()
	backupDir := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(backupDir, name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func wantBackups(t *testing.T, dir string, present bool, names ...string) {
	t.Helper()
	held := backups(t, dir)
	for _, name := range names {
		if slices.Contains(held, name) != present {
			t.Errorf("%s present = %v, want %v (backups: %v)", name, !present, present, held)
		}
	}
}

// vaultCopies are the copies of the vault's files in the backups directory, the plain ones included.
func vaultCopies(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	for _, name := range backups(t, dir) {
		if isCopyOf(name, append(vault.EncryptedFileNames(), vault.PlainFileName)) {
			found = append(found, name)
		}
	}
	return found
}

func TestPlainCopiesGoOnceThePassphraseIsSet(t *testing.T) {
	w := newMigrateWorld(t, vault.StateAbsent)
	vaulttest.Unencrypted(t, w.dir, vaulttest.Secret{Credential: "vault-reader", Role: "key-id", Value: "synthetic-id"})
	seedBackups(t, w.dir, append([]string{plainCopy, oldCopy}, bystanders...)...)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	const link = "secrets.json-20260102T000000Z-000.bak"
	linked := os.Symlink(outside, filepath.Join(w.dir, "backups", link)) == nil

	if got := w.service().RemovePlainCopies(); got != (CopyCleanup{}) {
		t.Fatalf("without a passphrase = %+v", got)
	}
	wantBackups(t, w.dir, true, plainCopy)
	if err := w.v.Encrypt(migratePassphrase); err != nil {
		t.Fatal(err)
	}
	if got := w.service().RemovePlainCopies(); got != (CopyCleanup{Deleted: 1}) {
		t.Fatalf("RemovePlainCopies() = %+v, want one deleted", got)
	}
	wantBackups(t, w.dir, false, plainCopy)
	wantBackups(t, w.dir, true, append([]string{oldCopy}, bystanders...)...)
	if linked {
		wantBackups(t, w.dir, true, link)
		if _, err := os.Stat(outside); err != nil {
			t.Errorf("the linked file: %v", err)
		}
	}
}

func TestPlainCopiesGoWithTheNextPassphraseOfAnEncryptedVault(t *testing.T) {
	for name, give := range map[string]func(v *vault.Vault) error{
		"unlock": func(v *vault.Vault) error { _, err := v.Unlock(migratePassphrase); return err },
		"read": func(v *vault.Vault) error {
			_, _, _, err := v.Get("vault-reader", "key-id", func(string) (string, error) { return migratePassphrase, nil })
			return err
		},
		"change": func(v *vault.Vault) error {
			if _, err := v.Unlock(migratePassphrase); err != nil {
				return err
			}
			v.TakePassphraseProof()
			return v.ChangePassphrase(migratePassphrase, "synthetic-next-1c4e")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newMigrateWorld(t, vault.StateLocked)
			seedBackups(t, w.dir, plainCopy, oldCopy)
			v := vault.New(w.dir)
			svc := ForVault(config.NewStore(w.path, setupCatalog{}), v, "cli", nil)
			if got := svc.RemovePlainCopies(); got.Deleted != 0 {
				t.Fatalf("on a locked vault = %+v", got)
			}
			if err := give(v); err != nil {
				t.Fatal(err)
			}
			if got := svc.RemovePlainCopies(); got != (CopyCleanup{Deleted: 1}) {
				t.Fatalf("RemovePlainCopies() = %+v, want one deleted", got)
			}
			wantBackups(t, w.dir, false, plainCopy)
			wantBackups(t, w.dir, true, oldCopy)
		})
	}
}

func TestPlainCopiesStay(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, w migrateWorld){
		"wrong passphrase": func(_ *testing.T, w migrateWorld) { _, _ = w.v.Unlock("synthetic-wrong") },
		"unreadable document": func(t *testing.T, w migrateWorld) {
			if _, err := w.v.Unlock(migratePassphrase); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.v.Dir(), "secrets.age"), []byte("damaged"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newMigrateWorld(t, vault.StateLocked)
			seedBackups(t, w.dir, plainCopy)
			prepare(t, w)
			if got := w.service().RemovePlainCopies(); got.Deleted != 0 {
				t.Fatalf("RemovePlainCopies() = %+v, want nothing", got)
			}
			wantBackups(t, w.dir, true, plainCopy)
		})
	}
}

func TestUndeletableCopiesAreAWarning(t *testing.T) {
	for name, block := range map[string]func(t *testing.T, dir string){
		"read-only directory": func(t *testing.T, dir string) {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("permissions do not keep this user from deleting")
			}
			seedBackups(t, dir, plainCopy)
			backupDir := filepath.Join(dir, "backups")
			if err := os.Chmod(backupDir, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(backupDir, 0o700) })
		},
		"linked directory": func(t *testing.T, dir string) {
			elsewhere := t.TempDir()
			seedBackups(t, elsewhere, plainCopy)
			if err := os.Symlink(filepath.Join(elsewhere, "backups"), filepath.Join(dir, "backups")); err != nil {
				t.Skip("no symbolic links")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newMigrateWorld(t, vault.StateLocked)
			block(t, w.dir)
			if _, err := w.v.Unlock(migratePassphrase); err != nil {
				t.Fatal(err)
			}
			got := w.service().RemovePlainCopies()
			if got.Deleted != 0 || !strings.Contains(got.Warning, filepath.Join(w.dir, "backups")) {
				t.Fatalf("RemovePlainCopies() = %+v, want a warning with the path", got)
			}
			wantBackups(t, w.dir, true, plainCopy)
		})
	}
}

func TestMigrationDeletesOlderVaultCopies(t *testing.T) {
	w := newMigrateWorld(t, vault.StateUnlocked)
	seedBackups(t, w.dir, append([]string{oldCopy}, bystanders...)...)
	m, err := w.service().MigrateSchema()
	if err != nil || m == nil || m.Copies != (CopyCleanup{Deleted: 1}) {
		t.Fatalf("MigrateSchema() = %+v, %v, want one older copy deleted", m, err)
	}
	wantBackups(t, w.dir, false, oldCopy)
	wantBackups(t, w.dir, true, bystanders...)
	for _, path := range m.VaultCopies {
		wantBackups(t, w.dir, true, filepath.Base(path))
	}
}

func TestOnlyTheCopiesOfTheLastRenameStay(t *testing.T) {
	for _, kind := range []string{RenameConnection, RenameCredential} {
		t.Run(kind, func(t *testing.T) {
			old := map[string]string{RenameConnection: "vault-wiki", RenameCredential: "vault-reader"}[kind]
			w := newRenameWorld(t)
			seedBackups(t, w.dir, oldCopy)
			rename := func(from, to string) (RenameResult, error) {
				plan, err := w.svc.PlanRename(kind, from, to, true)
				if err != nil {
					t.Fatal(err)
				}
				return w.svc.Rename(context.Background(), grantedProof(t), plan)
			}
			first, err := rename(old, old+"-a")
			if err != nil || len(first.VaultCopies) == 0 || first.DeletedCopies != 1 {
				t.Fatalf("first = %+v, %v", first, err)
			}
			second, err := rename(old+"-a", old+"-b")
			if err != nil || second.DeletedCopies != len(first.VaultCopies) {
				t.Fatalf("second = %+v, %v", second, err)
			}
			var want []string
			for _, path := range second.VaultCopies {
				want = append(want, filepath.Base(path))
			}
			slices.Sort(want)
			if got := vaultCopies(t, w.dir); !slices.Equal(got, want) {
				t.Errorf("vault copies = %v, want those of the second rename %v", got, want)
			}

			original := saveRename
			t.Cleanup(func() { saveRename = original })
			saveRename = func(func(*config.Config) error, *config.Config) error { return errors.New("synthetic") }
			if _, err := rename(old+"-b", old+"-c"); err == nil {
				t.Fatal("the rename did not fail")
			}
			if got := vaultCopies(t, w.dir); !slices.Equal(got, want) {
				t.Errorf("vault copies after a failed rename = %v, want %v", got, want)
			}
		})
	}
}
