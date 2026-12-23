package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

func TestEncryptUnencryptedVault(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	v := New(dir)
	vaulttest.Unencrypted(t, filepath.Dir(v.Dir()))
	if err := v.Set("wiki-reader", "token-id", "id-1", nil); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	if err := v.Encrypt("s3cret-phrase"); err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	if state, err := v.State(); err != nil || state != StateUnlocked {
		t.Fatalf("State() after Encrypt() = %v, %v, want unlocked, nil", state, err)
	}
	if _, err := os.Stat(v.plainPath()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the plaintext document survives encryption: %v", err)
	}

	// A fresh Vault value stands in for the next process: it must open with the passphrase alone.
	reopened := New(dir)
	if state, err := reopened.State(); err != nil || state != StateLocked {
		t.Fatalf("State() of a fresh Vault = %v, %v, want locked, nil", state, err)
	}
	value, found, _, err := reopened.Get("wiki-reader", "token-id", offering("s3cret-phrase"))
	if err != nil || !found || value != "id-1" {
		t.Fatalf("Get() after Encrypt() = %q, %v, %v, want id-1, true, nil", value, found, err)
	}
}

func TestEncryptAbsentVault(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	v := New(dir)

	if err := v.Encrypt("s3cret-phrase"); err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	if state, err := v.State(); err != nil || state != StateUnlocked {
		t.Fatalf("State() = %v, %v, want unlocked, nil", state, err)
	}

	if err := v.Set("wiki-reader", "token-id", "id-1", nil); err != nil {
		t.Fatalf("Set() after Encrypt() error = %v", err)
	}
	reopened := New(dir)
	if _, _, _, err := reopened.Get("wiki-reader", "token-id", offering("wrong")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("Get() with the wrong passphrase = %v, want ErrWrongPassphrase", err)
	}
}

func TestEncryptRefusals(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	v := New(dir)
	if err := v.Set("wiki-reader", "token-id", "id-1", offering("s3cret-phrase")); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	if err := v.Encrypt(""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Errorf("Encrypt(\"\") = %v, want ErrEmptyPassphrase", err)
	}
	if err := v.Encrypt("another-phrase"); !errors.Is(err, ErrAlreadyEncrypted) {
		t.Errorf("Encrypt() of an already encrypted vault = %v, want ErrAlreadyEncrypted", err)
	}
	// Neither refusal touched the key: the original passphrase still opens it.
	reopened := New(dir)
	if _, found, _, err := reopened.Get("wiki-reader", "token-id", offering("s3cret-phrase")); err != nil || !found {
		t.Fatalf("Get() after the refusals = found %v, err %v, want true, nil", found, err)
	}
}

func TestChangePassphrase(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	v := New(dir)
	if err := v.Set("wiki-reader", "token-id", "id-1", offering("old-phrase")); err != nil {
		t.Fatalf("Set() error = %v", err)
	}

	if err := v.ChangePassphrase("old-phrase", "new-phrase"); err != nil {
		t.Fatalf("ChangePassphrase() error = %v", err)
	}

	reopened := New(dir)
	if _, _, _, err := reopened.Get("wiki-reader", "token-id", offering("old-phrase")); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("Get() with the old passphrase = %v, want ErrWrongPassphrase", err)
	}
	value, found, _, err := reopened.Get("wiki-reader", "token-id", offering("new-phrase"))
	if err != nil || !found || value != "id-1" {
		t.Fatalf("Get() with the new passphrase = %q, %v, %v, want id-1, true, nil", value, found, err)
	}
}

// A wrong current passphrase changes nothing: key.age stays byte for byte the file it was.
func TestChangePassphraseWrongOldLeavesTheKeyUntouched(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()
	v := New(dir)
	if err := v.Set("wiki-reader", "token-id", "id-1", offering("old-phrase")); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	before, err := os.ReadFile(v.keyPath())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	if err := v.ChangePassphrase("wrong-phrase", "new-phrase"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("ChangePassphrase() with the wrong old passphrase = %v, want ErrWrongPassphrase", err)
	}

	after, err := os.ReadFile(v.keyPath())
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("key.age changed although the old passphrase was wrong")
	}
	reopened := New(dir)
	if _, found, _, err := reopened.Get("wiki-reader", "token-id", offering("old-phrase")); err != nil || !found {
		t.Fatalf("Get() with the original passphrase = found %v, err %v, want true, nil", found, err)
	}
}

func TestChangePassphraseRefusals(t *testing.T) {
	lowWorkFactor(t)
	dir := t.TempDir()

	absent := New(dir)
	if err := absent.ChangePassphrase("old", "new"); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("ChangePassphrase() of an absent vault = %v, want ErrNotEncrypted", err)
	}

	unencrypted := New(dir)
	vaulttest.Unencrypted(t, filepath.Dir(unencrypted.Dir()))
	if err := unencrypted.Set("wiki-reader", "token-id", "id-1", nil); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	if err := unencrypted.ChangePassphrase("old", "new"); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("ChangePassphrase() of an unencrypted vault = %v, want ErrNotEncrypted", err)
	}

	encryptedDir := t.TempDir()
	encrypted := New(encryptedDir)
	if err := encrypted.Set("wiki-reader", "token-id", "id-1", offering("s3cret-phrase")); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	if err := encrypted.ChangePassphrase("s3cret-phrase", ""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Errorf("ChangePassphrase() to an empty passphrase = %v, want ErrEmptyPassphrase", err)
	}
}

// filesOf reads every regular file directly under dir, keyed by name, so a test can prove a refused write
// changed nothing byte for byte.
func filesOf(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	out := map[string][]byte{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		out[e.Name()] = data
	}
	return out
}

// TestEncryptDropsFilesOfAnEarlierKey puts back what a switch to unencrypted that could not remove every file leaves.
func TestEncryptDropsFilesOfAnEarlierKey(t *testing.T) {
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token-id", "id-1", offering("old-phrase")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.CreateToken("agent", []string{"wiki"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := v.SetUpdateBehaviour(UpdateLock); err != nil {
		t.Fatal(err)
	}
	stale := map[string][]byte{}
	for _, name := range []string{tokensFile, settingsFile} {
		data, err := os.ReadFile(filepath.Join(v.Dir(), name))
		if err != nil {
			t.Fatal(err)
		}
		stale[name] = data
	}
	if err := v.kv.Decrypt("old-phrase"); err != nil {
		t.Fatal(err)
	}
	for name, data := range stale {
		if err := os.WriteFile(filepath.Join(v.Dir(), name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Encrypt("new-phrase"); err != nil {
		t.Fatal(err)
	}

	reopened := New(filepath.Dir(v.Dir()))
	if _, err := reopened.Unlock("new-phrase"); err != nil {
		t.Fatal(err)
	}
	if settings, err := reopened.Settings(); err != nil || settings != DefaultSettings() {
		t.Errorf("Settings() = %+v, %v, want the defaults", settings, err)
	}
	if _, err := reopened.CreateToken("agent", []string{"wiki"}, nil); err != nil {
		t.Errorf("CreateToken() = %v", err)
	}
}
