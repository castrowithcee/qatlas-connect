package manage

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A vault a first setup just made gets a recovery key the same way as any other.
func TestNewRecoveryKeyForANewVault(t *testing.T) {
	dir := t.TempDir()
	v := vault.New(dir)
	svc := ForVault(config.NewStore(filepath.Join(dir, "config.yaml")), v, connlog.SurfaceTUI, nil).WithVaultProcessSupport(false)
	if _, _, err := svc.NewRecoveryKey(t.Context(), migratePassphrase); !errors.Is(err, vault.ErrNotEncrypted) {
		t.Fatalf("NewRecoveryKey() without a vault = %v, want ErrNotEncrypted", err)
	}
	if _, err := CreateVault(v, migratePassphrase); err != nil {
		t.Fatal(err)
	}
	key, notice, err := svc.NewRecoveryKey(t.Context(), migratePassphrase)
	if err != nil || key == "" || notice != "" {
		t.Fatalf("NewRecoveryKey() = a key %v, %q, %v", key != "", notice, err)
	}
	if _, err := svc.ResetPassphrase(t.Context(), key, "", "", ""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Errorf("ResetPassphrase(\"\") = %v, want ErrEmptyPassphrase", err)
	}
	if _, err := svc.ResetPassphrase(t.Context(), key, "other-phrase", "", ""); err != nil {
		t.Fatalf("ResetPassphrase() = %v", err)
	}
	if _, err := VerifyAdmin(vault.New(dir), "other-phrase"); err != nil {
		t.Errorf("VerifyAdmin(new passphrase) = %v", err)
	}
	if _, err := svc.RemoveRecoveryKey(t.Context(), "other-phrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResetPassphrase(t.Context(), key, "third-phrase", "", ""); !errors.Is(err, ErrNoRecoveryKey) {
		t.Errorf("ResetPassphrase() with a removed key = %v, want ErrNoRecoveryKey", err)
	}
}

// Neither a backup of the vault's files nor an export carries the recovery key or the vault's key file for it.
func TestRecoveryKeyStaysOutOfBackupsAndExports(t *testing.T) {
	w := secretsWorld(t)
	key, _, err := w.svc.NewRecoveryKey(t.Context(), secVaultPP)
	if err != nil {
		t.Fatal(err)
	}
	copies, err := w.svc.backupVaultFiles(w.secrets.vault)
	if err != nil || len(copies) == 0 {
		t.Fatalf("backupVaultFiles() = %v, %v", copies, err)
	}
	out, _ := plainWithSecrets(t, w, SecretExport{})
	for _, file := range append(copies, out) {
		if strings.Contains(filepath.Base(file), vault.RecoveryKeyFile) {
			t.Errorf("%s copies the vault's key file for the recovery key", file)
		}
		if data, _ := os.ReadFile(file); strings.Contains(strings.ToUpper(string(data)), key) {
			t.Errorf("%s carries the recovery key", file)
		}
	}
}

// Putting the vault's backed-up files back brings no replaced or removed recovery key back, and a copy of its
// key file that a release without this rule made goes with the key.
func TestARestoredBackupBringsNoEarlierRecoveryKeyBack(t *testing.T) {
	w := newMigrateWorld(t, vault.StateLocked)
	svc := w.service()
	first, _, err := svc.NewRecoveryKey(t.Context(), migratePassphrase)
	if err != nil {
		t.Fatal(err)
	}
	copies, err := svc.backupVaultFiles(w.v)
	if err != nil {
		t.Fatal(err)
	}
	const foreignCopy = vault.RecoveryKeyFile + "-20260101T000000Z-000.bak"
	seedBackups(t, w.dir, foreignCopy)
	restore := func() {
		t.Helper()
		for _, path := range copies {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			name := regexp.MustCompile(`-\d{8}T\d{6}Z-\d{3}\.bak$`).ReplaceAllString(filepath.Base(path), "")
			if err := os.WriteFile(filepath.Join(w.v.Dir(), name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	second, _, err := svc.NewRecoveryKey(t.Context(), migratePassphrase)
	if err != nil {
		t.Fatal(err)
	}
	wantBackups(t, w.dir, false, foreignCopy)
	restore()
	if _, err := svc.ResetPassphrase(t.Context(), first, "other-phrase", "", ""); !errors.Is(err, ErrWrongRecoveryKey) {
		t.Errorf("the replaced key after a restore: %v, want ErrWrongRecoveryKey", err)
	}
	if _, err := svc.RemoveRecoveryKey(t.Context(), migratePassphrase); err != nil {
		t.Fatal(err)
	}
	restore()
	if _, err := svc.ResetPassphrase(t.Context(), second, "other-phrase", "", ""); !errors.Is(err, ErrNoRecoveryKey) {
		t.Errorf("the removed key after a restore: %v, want ErrNoRecoveryKey", err)
	}
}
