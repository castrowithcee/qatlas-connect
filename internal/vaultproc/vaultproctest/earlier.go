package vaultproctest

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// EarlierVault is the encrypted vault release v3.10.0 wrote with an X25519 key, a compat fixture of package
// vault, as a path from a package directory beside it; EarlierPassphrase is its passphrase.
const (
	EarlierVault      = "../vault/testdata/compat/v3.10.0/encrypted"
	EarlierPassphrase = "fixture-phrase"
)

// CopyEarlierVault copies EarlierVault into vaultDir, privately as a vault requires, and returns its X25519
// key, read from the key file with EarlierPassphrase rather than by an unlock, which would move the vault.
func CopyEarlierVault(t testing.TB, vaultDir string) *kitvault.Key {
	t.Helper()
	if err := os.MkdirAll(vaultDir, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(EarlierVault)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(EarlierVault, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(vaultDir, e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id, err := age.NewScryptIdentity(EarlierPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := os.ReadFile(filepath.Join(vaultDir, "key.age"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(wrapped), id)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	key, err := kitvault.ParseKey(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}
	return key
}
