package manage

import "github.com/castrowithcee/qatlas-connect/internal/vault"

// The refusals of CreateVault a surface words itself.
var (
	ErrEmptyPassphrase = vault.ErrEmptyPassphrase
	ErrVaultExists     = vault.ErrExists
)

// VaultMissing reports that v is configured and nothing of a vault exists, the one case a surface leads a person
// through setting it up. A vault that cannot be read or has no passphrase is not missing.
func VaultMissing(v *vault.Vault) bool {
	if v == nil {
		return false
	}
	missing, err := v.Missing()
	return err == nil && missing
}

// CreateVault makes the empty encrypted vault of a first setup; see vault.Vault.Create. It approves no
// connection: the new vault holds no secret to read. It derives a key, so a surface runs it off its event loop.
// The new passphrase gives the proof.
func CreateVault(v *vault.Vault, passphrase string) (AdminProof, error) {
	if v == nil {
		return AdminProof{}, ErrNoVault
	}
	return provenBy(v.Create(passphrase))
}
