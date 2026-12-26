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

// FirstSecret is what a surface knows of the vault before it offers a passphrase for the first secret of it.
type FirstSecret struct {
	v             *vault.Vault
	absent, keyed bool
}

// BeforeFirstSecret looks at v before that offer. A file an earlier vault left behind makes no vault.
func BeforeFirstSecret(v *vault.Vault) FirstSecret {
	absent, err := NeedsPassphraseOffer(v)
	return FirstSecret{v: v, absent: err == nil && absent, keyed: v != nil && v.HasRecoveryKey()}
}

// Expected reports that a secret stored now makes the vault.
func (f FirstSecret) Expected() bool { return f.absent }

// Made reports that the vault came since. needsKey is false where it has a recovery key by now: another program
// made both meanwhile, and a new key would silently take the place of one a person wrote down.
func (f FirstSecret) Made() (made, needsKey bool) {
	if !f.absent {
		return false, false
	}
	if absent, err := NeedsPassphraseOffer(f.v); err != nil || absent {
		return false, false
	}
	return true, f.keyed || !f.v.HasRecoveryKey()
}
