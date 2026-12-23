package manage

import (
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// A consent sends the secrets of a vault credential sealed unless the vault is known to be unencrypted;
// those of a keyring credential stay open.
func TestConsentTrustFollowsTheVault(t *testing.T) {
	inVault := config.Credential{Type: config.CredentialTypeVault}
	inKeyring := config.Credential{Type: config.CredentialTypeKeyring}
	secrets := newFakeSecrets()
	svc := &Service{secrets: secrets}
	sealed := func() bool { return svc.consentTrust(inVault).Sealed }

	if !sealed() || svc.consentTrust(inKeyring).Sealed {
		t.Fatal("without a vault: want a vault credential sealed and a keyring one open")
	}
	plain := vault.New(t.TempDir())
	secrets.vault = plain
	if sealed() {
		t.Error("an absent vault seals")
	}
	vaulttest.Unencrypted(t, filepath.Dir(plain.Dir()))
	if err := plain.Set("c", "token", "value-plain", nil); err != nil {
		t.Fatal(err)
	}
	if sealed() {
		t.Error("an unencrypted vault seals")
	}
	encrypted := vault.New(t.TempDir())
	if err := encrypted.Set("c", "token", "value-sealed",
		func(string) (string, error) { return "phrase-for-tests", nil }); err != nil {
		t.Fatal(err)
	}
	secrets.vault = encrypted
	if !sealed() || svc.consentTrust(inKeyring).Sealed {
		t.Error("an encrypted vault: want a vault credential sealed and a keyring one open")
	}
}
