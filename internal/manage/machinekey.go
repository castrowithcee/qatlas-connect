package manage

import (
	"context"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// OpenWithMachineKey opens the locked vault of the service's configuration with its machine key and hands it
// to a vault process, where client finds none and the vault's own settings keep it unlocked (see
// vaultproc.OpenWithMachineKey). It reports whether it did; a nil service opens nothing.
func (s *Service) OpenWithMachineKey(ctx context.Context, client *vaultproc.Client) bool {
	if s == nil {
		return false
	}
	path, err := filepath.Abs(s.Path())
	if err != nil {
		return false
	}
	opened, _ := vaultproc.OpenWithMachineKey(ctx, path, client)
	return opened
}

// VaultKept reports whether v is kept unlocked, as the window that holds its key reads it from its settings
// or as the running vault process reports it; false where neither can tell.
func VaultKept(ctx context.Context, v *vault.Vault) bool {
	if v == nil || !vaultproc.Supported {
		return false
	}
	if KeepUnlocked(v) {
		return true
	}
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		return false
	}
	status, err := client.Status(ctx)
	return err == nil && status.KeepUnlocked
}

// SetVaultSettings stores what next changes in shown, the settings a person saw, in the settings of v, unlocked
// in this process (see vault.Vault.ChangeSettings).
// A vault no longer kept unlocked is locked again: its vault process, started without limits, is locked, and
// note says so as LockVaultProcess does with why and then, "" when none ran.
func (s *Service) SetVaultSettings(ctx context.Context, proof AdminProof, v *vault.Vault, shown, next vault.Settings, why, then string) (
	note string, err error) {
	if err := demandProof(v, proof); err != nil {
		return "", err
	}
	if err := v.ChangeSettings(shown, next); err != nil {
		return "", err
	}
	if s != nil && shown.KeepUnlocked && !next.KeepUnlocked {
		return s.LockVaultProcess(ctx, why, then), nil
	}
	return "", nil
}
