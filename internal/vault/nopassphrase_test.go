package vault

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const plainCanary = "synthetic-plain-canary"

func plainVault(t *testing.T) *Vault {
	t.Helper()
	lowWorkFactor(t)
	return New(vaulttest.Unencrypted(t, t.TempDir(),
		vaulttest.Secret{Credential: "wiki-reader", Role: "token", Value: plainCanary},
		vaulttest.Secret{Credential: "crm-key", Role: "token", Value: "synthetic-other"}))
}

// Every way into a vault without a passphrase fails with ErrNoPassphrase, never as an absent secret, and
// leaves its files as they are, whatever passphrase is offered.
func TestVaultWithoutAPassphraseIsNeitherReadNorWritten(t *testing.T) {
	never := func(string) (string, error) {
		t.Error("a passphrase was asked for")
		return "phrase", nil
	}
	for name, access := range map[string]func(v *Vault) error{
		"get": func(v *Vault) error {
			value, found, _, err := v.Get("wiki-reader", "token", never)
			if value != "" || found {
				t.Error("Get() handed a secret out")
			}
			return err
		},
		"get of an unknown role": func(v *Vault) error { _, _, _, err := v.Get("wiki-reader", "none", never); return err },
		"has entry":              func(v *Vault) error { _, err := v.HasEntry("wiki-reader"); return err },
		"entry ids":              func(v *Vault) error { _, err := v.EntryCredentialIDs(); return err },
		"stored roles":           func(v *Vault) error { _, err := v.StoredRoles(); return err },
		"known names":            func(v *Vault) error { _, err := v.KnownNames(); return err },
		"pending writes":         func(v *Vault) error { _, err := v.PendingWrites(); return err },
		"set":                    func(v *Vault) error { return v.Set("wiki-reader", "token", "synthetic-new", never) },
		"set undoable with id": func(v *Vault) error {
			_, err := v.SetUndoableWithID("new", "c0ffee", "token", "synthetic-new", never)
			return err
		},
		"record credential ids": func(v *Vault) error {
			_, _, err := v.RecordCredentialIDs(map[string]string{"wiki-reader": "c0ffee"})
			return err
		},
		"delete": func(v *Vault) error { _, err := v.Delete("wiki-reader", "token", never); return err },
		"replace role": func(v *Vault) error {
			_, _, err := v.ReplaceRole("wiki-reader", "token", plainCanary, "synthetic-new")
			return err
		},
		"rename credential": func(v *Vault) error {
			_, _, err := v.RenameCredential(CredentialRename{From: "wiki-reader", To: "reader", Entry: true})
			return err
		},
		"clear rename marker": func(v *Vault) error { return v.ClearRenameMarker("wiki-reader") },
		"checkpoint":          func(v *Vault) error { _, err := v.Checkpoint(); return err },
	} {
		t.Run(name, func(t *testing.T) {
			v := plainVault(t)
			before := filesOf(t, v.Dir())
			err := access(v)
			if !errors.Is(err, ErrNoPassphrase) || strings.Contains(err.Error(), plainCanary) {
				t.Errorf("error = %v, want ErrNoPassphrase without a value", err)
			}
			if got := filesOf(t, v.Dir()); !reflect.DeepEqual(got, before) {
				t.Error("the refused access changed the vault directory")
			}
		})
	}
}

func TestStatusOfAVaultWithoutAPassphrase(t *testing.T) {
	st, err := plainVault(t).Status()
	if err != nil || st.State != StateUnencrypted || st.Entries != -1 ||
		!strings.Contains(st.Warning, "no passphrase yet") || !strings.Contains(st.Warning, "qconnect vault encrypt") {
		t.Errorf("Status() = %+v, %v, want an unknown count and the next step", st, err)
	}
}

// wantNoPlaintext fails where a file below the vault directory of v holds a secret of plainVault.
func wantNoPlaintext(t *testing.T, v *Vault) {
	t.Helper()
	err := filepath.WalkDir(v.Dir(), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), "synthetic-") {
			t.Errorf("%s holds a secret in plaintext", path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func wantEncryptedWhole(t *testing.T, v *Vault, passphrase string) {
	t.Helper()
	wantNoPlaintext(t, v)
	again := New(filepath.Dir(v.Dir()))
	if _, err := again.Unlock(passphrase); err != nil {
		t.Fatal(err)
	}
	mustValue(t, again, "wiki-reader", "token", plainCanary)
	mustValue(t, again, "crm-key", "token", "synthetic-other")
}

// Encrypt takes every secret over, and no write, undo or restore after it brings plaintext back.
func TestEncryptTakesEverySecretOverForGood(t *testing.T) {
	v := plainVault(t)
	if err := v.Encrypt("phrase"); err != nil {
		t.Fatal(err)
	}
	restore, err := v.Checkpoint()
	if err != nil {
		t.Fatal(err)
	}
	undo, err := v.SetUndoable("wiki-reader", "token", "synthetic-new", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(undo(), restore()); err != nil {
		t.Fatal(err)
	}
	wantEncryptedWhole(t, v, "phrase")
}

// The plaintext document stays until the encrypted vault is complete. Whatever an interrupted Encrypt left
// beside it, it still counts, hands nothing out, and the next Encrypt takes it over.
func TestInterruptedEncryptIsRepeated(t *testing.T) {
	complete := func(v *Vault) error { return v.Encrypt("first-phrase") }
	for name, left := range map[string][]string{
		"before the key":      {recipientFile, secretsFile},
		"before the removal":  {recipientFile, secretsFile, keyFile},
		"after the recipient": {recipientFile},
	} {
		t.Run(name, func(t *testing.T) {
			v := plainVault(t)
			plain, err := os.ReadFile(v.plainPath())
			if err != nil {
				t.Fatal(err)
			}
			if err := complete(v); err != nil {
				t.Fatal(err)
			}
			files := filesOf(t, v.Dir())
			for file := range files {
				keep := false
				for _, l := range left {
					keep = keep || l == file
				}
				if !keep {
					if err := os.Remove(filepath.Join(v.Dir(), file)); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := os.WriteFile(v.plainPath(), plain, 0o600); err != nil {
				t.Fatal(err)
			}

			again := New(filepath.Dir(v.Dir()))
			if _, _, _, err := again.Get("wiki-reader", "token", offering("first-phrase")); !errors.Is(err, ErrNoPassphrase) {
				t.Errorf("Get() after the interruption = %v, want ErrNoPassphrase", err)
			}
			if err := again.Encrypt("second-phrase"); err != nil {
				t.Fatal(err)
			}
			wantEncryptedWhole(t, again, "second-phrase")
		})
	}
}

// An Encrypt that cannot make way for the new vault leaves the plaintext document alone.
func TestFailedEncryptKeepsThePlaintext(t *testing.T) {
	v := plainVault(t)
	before, err := os.ReadFile(v.plainPath())
	if err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(v.Dir(), earlierPartDir)
	for _, path := range []string{blocker, v.secretsPath()} {
		if err := os.WriteFile(path, []byte("in the way"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Encrypt("phrase"); err == nil {
		t.Fatal("Encrypt() succeeded although the earlier secrets.age could not be moved")
	}
	if after, err := os.ReadFile(v.plainPath()); err != nil || string(after) != string(before) {
		t.Errorf("secrets.json after a failed Encrypt() changed: %v", err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if err := v.Encrypt("phrase"); err != nil {
		t.Fatal(err)
	}
	wantEncryptedWhole(t, v, "phrase")
}
