package manage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// keptTransferWorld is secretsWorld with an encrypted vault kept unlocked, and its machine key file.
func keptTransferWorld(t *testing.T) (*transferWorld, *vault.Vault, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	w := newTransferWorld(t, transferSource)
	v := vault.New(w.dir)
	w.secrets.vault = v
	if err := v.Set("spare-key", "api-key", secVault, asking(secVaultPP)); err != nil {
		t.Fatal(err)
	}
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	path, err := vault.MachineKeyPath(v.Dir())
	if err != nil {
		t.Fatal(err)
	}
	return w, v, path
}

// Neither a backup of the vault's files nor an export carries the machine key, its path, or the vault's key
// file for it.
func TestMachineKeyStaysOutOfBackupsAndExports(t *testing.T) {
	w, v, path := keptTransferWorld(t)
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copies, err := w.svc.backupVaultFiles(v)
	if err != nil || len(copies) == 0 {
		t.Fatalf("backupVaultFiles() = %v, %v", copies, err)
	}
	out, _ := exportWithSecrets(t, w, SecretExport{Unencrypted: true})
	for _, file := range append(copies, out) {
		if strings.Contains(filepath.Base(file), vault.MachineKeyFile) {
			t.Errorf("%s copies the vault's key file for the machine key", file)
		}
		data, _ := os.ReadFile(file)
		if strings.Contains(string(data), strings.TrimSpace(string(key))) || strings.Contains(string(data), path) {
			t.Errorf("%s carries the machine key or its path", file)
		}
	}
}

// A vault kept unlocked has no maximum unlock time in a window either; admin checks still need the passphrase.
func TestKeptUnlockedVaultHasNoMaximumAndProvesNoPerson(t *testing.T) {
	_, v, _ := keptTransferWorld(t)
	settings, _ := v.Settings()
	settings.MaxUnlock = time.Hour
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if got := MaxUnlock(v); got != 0 {
		t.Fatalf("MaxUnlock() = %v, want none while the vault is kept unlocked", got)
	}
	opened := vault.New(filepath.Dir(v.Dir()))
	if ok, err := opened.UnlockWithMachineKey(); !ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v", ok, err)
	}
	if err := VerifyAdmin(opened, "wrong-"+secVaultPP); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("VerifyAdmin(wrong) on a vault opened with its machine key = %v, want ErrWrongPassphrase", err)
	}
}

// After a lock took the machine key away, proving the passphrase for a managing action brings none back.
func TestAdminPassphraseMakesNoMachineKeyAfterALock(t *testing.T) {
	w, _, path := keptTransferWorld(t)
	if err := vault.New(w.dir).RemoveMachineKey(); err != nil {
		t.Fatal(err)
	}
	if err := VerifyAdmin(vault.New(w.dir), secVaultPP); err != nil {
		t.Fatalf("VerifyAdmin() = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the machine key file after a managing action: %v, want it gone", err)
	}
	if ok, err := vault.New(w.dir).UnlockWithMachineKey(); ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v, want the vault locked", ok, err)
	}
}
