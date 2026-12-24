package manage

import (
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultmigrate"
)

// The writes of packages that cannot demand a proof themselves. Surfaces call these, never those packages'
// own functions or methods, which a test enforces.

// ApproveConnections is approval.Approve for exactly the named connections. No name approves nothing.
func ApproveConnections(proof AdminProof, cfg *config.Config, v *vault.Vault, names []string) ([]string, error) {
	if err := demandProof(v, proof); err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, nil
	}
	return approval.Approve(cfg, v, names)
}

// RevokeApprovals is approval.Revoke.
func RevokeApprovals(proof AdminProof, v *vault.Vault, names []string) (int, error) {
	if err := demandProof(v, proof); err != nil {
		return 0, err
	}
	return approval.Revoke(v, names)
}

// WriteMigration is vaultmigrate.Write.
func WriteMigration(proof AdminProof, v *vault.Vault, cfg *config.Config, plan []vaultmigrate.Entry,
	offer vault.PassphraseFunc) error {
	if err := demandProof(v, proof); err != nil {
		return err
	}
	return vaultmigrate.Write(v, cfg, plan, offer)
}

// SwitchMigrated is vaultmigrate.SwitchCredentials, after WriteMigration filled v.
func SwitchMigrated(proof AdminProof, v *vault.Vault, store *config.Store, cfg *config.Config, base config.Revision,
	switched []string) error {
	if err := demandProof(v, proof); err != nil {
		return err
	}
	return vaultmigrate.SwitchCredentials(store, cfg, base, switched)
}

// CreateToken is vault.Vault.CreateToken.
func CreateToken(proof AdminProof, v *vault.Vault, name string, models []string, expires *time.Time) (vault.Token, error) {
	if err := demandProof(v, proof); err != nil {
		return vault.Token{}, err
	}
	return v.CreateToken(name, models, expires)
}

// RevokeToken is vault.Vault.RevokeToken.
func RevokeToken(proof AdminProof, v *vault.Vault, name string) error {
	if err := demandProof(v, proof); err != nil {
		return err
	}
	return v.RevokeToken(name)
}

// SetUpdateBehaviour is vault.Vault.SetUpdateBehaviour.
func SetUpdateBehaviour(proof AdminProof, v *vault.Vault, behaviour vault.UpdateBehaviour) error {
	if err := demandProof(v, proof); err != nil {
		return err
	}
	return v.SetUpdateBehaviour(behaviour)
}
