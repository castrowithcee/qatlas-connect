package manage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const firstVaultPassphrase = "correct horse battery staple"

func TestCreateVaultMakesAnEmptyEncryptedVault(t *testing.T) {
	dir := t.TempDir()
	v := vault.New(dir)
	if !VaultMissing(v) {
		t.Fatal("VaultMissing() = false without a vault")
	}
	if _, err := CreateVault(v, ""); !errors.Is(err, vault.ErrEmptyPassphrase) {
		t.Fatalf("CreateVault(\"\") = %v", err)
	}
	if !VaultMissing(v) {
		t.Fatal("an empty passphrase made a vault")
	}
	if _, err := CreateVault(v, firstVaultPassphrase); err != nil {
		t.Fatal(err)
	}
	again := vault.New(dir)
	if state, err := again.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("State() = %q, %v", state, err)
	}
	if VaultMissing(again) {
		t.Error("VaultMissing() = true with a vault")
	}
	if n, err := again.Unlock(firstVaultPassphrase); err != nil {
		t.Fatalf("Unlock() = %v, %v", n, err)
	}
}

// Another process made the vault between the check and the write: it stays byte for byte.
func TestCreateVaultNeverOverwritesAVaultThatAppeared(t *testing.T) {
	dir := t.TempDir()
	late := vault.New(dir)
	if !VaultMissing(late) {
		t.Fatal("VaultMissing() = false without a vault")
	}
	if _, err := CreateVault(vault.New(dir), firstVaultPassphrase); err != nil {
		t.Fatal(err)
	}
	before := vaultFiles(t, dir)
	if _, err := CreateVault(late, "another passphrase"); !errors.Is(err, vault.ErrExists) {
		t.Fatalf("CreateVault() = %v, want ErrExists", err)
	}
	assertUntouched(t, dir, before)
}

// A vault without a passphrase, and one that cannot be read, is not a missing vault.
func TestAnExistingVaultIsNotMissing(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"unencrypted": func(t *testing.T, dir string) { vaulttest.Unencrypted(t, dir) },
		"damaged": func(t *testing.T, dir string) {
			// A document whose key is gone.
			path := filepath.Join(dir, vault.DirName)
			if err := os.MkdirAll(path, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(path, "secrets.age"), []byte("not an age file"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"unreadable": func(t *testing.T, dir string) {
			// The vault directory is a file, so nothing below it can be looked at.
			if err := os.WriteFile(filepath.Join(dir, vault.DirName), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, make := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			make(t, dir)
			v := vault.New(dir)
			if name == "unreadable" {
				// Windows reports a file in place of the directory as nothing there, so only the refusal counts.
				if _, err := CreateVault(v, firstVaultPassphrase); err == nil {
					t.Fatal("CreateVault() over a file succeeded")
				}
				return
			}
			before := vaultFiles(t, dir)
			if VaultMissing(v) {
				t.Error("VaultMissing() = true")
			}
			if _, err := CreateVault(v, firstVaultPassphrase); err == nil {
				t.Error("CreateVault() succeeded")
			}
			assertUntouched(t, dir, before)
		})
	}
}

func vaultFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(dir, vault.DirName))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if data, err := os.ReadFile(filepath.Join(dir, vault.DirName, e.Name())); err == nil {
			files[e.Name()] = string(data)
		}
	}
	return files
}

func assertUntouched(t *testing.T, dir string, before map[string]string) {
	t.Helper()
	after := vaultFiles(t, dir)
	for name, data := range before {
		if after[name] != data {
			t.Errorf("%s changed", name)
		}
	}
	for name := range after {
		// The write lock is no part of the vault.
		if _, ok := before[name]; !ok && filepath.Ext(name) != ".lock" {
			t.Errorf("%s appeared", name)
		}
	}
}

// The first secret needs a recovery key also where an earlier vault left files behind, and none where another
// program made the vault and its key meanwhile.
func TestFirstSecretTellsWhoMadeTheVault(t *testing.T) {
	for name, tt := range map[string]struct {
		before, during func(t *testing.T, v *vault.Vault)
		made, needsKey bool
	}{
		"nothing stored": {},
		"stored":         {during: createForTest, made: true, needsKey: true},
		"files left behind": {before: func(t *testing.T, v *vault.Vault) {
			writeLeftOver(t, v, "secrets.age")
			writeLeftOver(t, v, vault.RecoveryKeyFile)
		}, during: func(t *testing.T, v *vault.Vault) {
			offer := func(string) (string, error) { return firstVaultPassphrase, nil }
			if err := v.Set("book", "token", "synthetic", offer); err != nil {
				t.Fatal(err)
			}
		}, made: true, needsKey: true},
		"another program": {during: func(t *testing.T, v *vault.Vault) {
			createForTest(t, v)
			if _, err := v.NewRecoveryKey(firstVaultPassphrase); err != nil {
				t.Fatal(err)
			}
		}, made: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.before != nil {
				tt.before(t, vault.New(dir))
			}
			first := BeforeFirstSecret(vault.New(dir))
			if !first.Expected() {
				t.Fatal("Expected() = false without a vault")
			}
			if tt.during != nil {
				tt.during(t, vault.New(dir))
			}
			if made, needsKey := first.Made(); made != tt.made || needsKey != tt.needsKey {
				t.Errorf("Made() = %v, %v, want %v, %v", made, needsKey, tt.made, tt.needsKey)
			}
			if tt.made && BeforeFirstSecret(vault.New(dir)).Expected() {
				t.Error("Expected() = true with a vault")
			}
		})
	}
}

func createForTest(t *testing.T, v *vault.Vault) {
	t.Helper()
	if _, err := CreateVault(v, firstVaultPassphrase); err != nil {
		t.Fatal(err)
	}
}

func writeLeftOver(t *testing.T, v *vault.Vault, name string) {
	t.Helper()
	if err := os.MkdirAll(v.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Dir(), name), []byte("left over"), 0o600); err != nil {
		t.Fatal(err)
	}
}
