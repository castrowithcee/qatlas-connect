package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// 'vault encrypt' deletes the unencrypted copies of the vault and says so.
func TestVaultEncryptDeletesPlainCopies(t *testing.T) {
	dir := vaultCredentialFixture(t)
	vaulttest.Unencrypted(t, filepath.Dir(vault.New(dir).Dir()),
		vaulttest.Secret{Credential: "wiki-vault", Role: "token-id", Value: canaryVault})
	copied := filepath.Join(dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	withVaultPassphrase(t, sequencedPassphrases("s3cret-phrase", "s3cret-phrase"))
	code, _, stderr := runWithInput(t, &Options{}, "", "vault", "encrypt", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stderr, "old copies of the vault deleted from backups/: 1") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("the copy: %v, want it gone", err)
	}
}
