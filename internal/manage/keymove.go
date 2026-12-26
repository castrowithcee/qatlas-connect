package manage

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// startVaultProcess starts a vault process: vaultproc.StartProcess for a real run, which starts a second copy
// of the running program. A test replaces it with one that serves from the test process.
var startVaultProcess = vaultproc.StartProcess

// ReplaceEarlierKeyProcess replaces the vault process that still holds the key v had before an unlock in this
// process moved v to a hybrid key: it is locked (see vaultproc.EndEarlierKey) and a vault process is started
// with what v holds now, for the configuration file at configPath. It returns the id of the process locked
// and the status of the one started; 0 and nothing started where no process held the earlier key alone.
func ReplaceEarlierKeyProcess(ctx context.Context, configPath string, v *vault.Vault) (int, vaultproc.Status, error) {
	ended, err := vaultproc.EndEarlierKey(ctx, v)
	if err != nil || ended == 0 {
		return 0, vaultproc.Status{}, err
	}
	status, err := handToVaultProcess(ctx, configPath, v)
	return ended, status, err
}

// handToVaultProcess starts a vault process with what the unlocked v holds now, for the configuration file at
// configPath. One that already answers for v is left alone.
func handToVaultProcess(ctx context.Context, configPath string, v *vault.Vault) (vaultproc.Status, error) {
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		return vaultproc.Status{}, err
	}
	snap, err := v.Snapshot()
	if err != nil {
		return vaultproc.Status{}, err
	}
	return startVaultProcess(ctx, configPath, snap, client)
}

// HandOverNewVault hands the vault of s, right after a first setup created it in this run, to a vault process,
// so that calls find it unlocked. It returns "", also where this platform runs no vault process or s has no
// vault, or the redacted warning why none started, which carries no secret value.
func (s *Service) HandOverNewVault(ctx context.Context) string {
	v := s.vault()
	if !s.processOK || v == nil {
		return ""
	}
	path, err := filepath.Abs(s.Path())
	if err == nil {
		_, err = handToVaultProcess(ctx, path, v)
	}
	if err != nil {
		return s.redact(fmt.Sprintf("warning: the vault is set up, but calls still find it locked, because no vault "+
			"process started: %s; %s", err, secret.VaultProcessRemedy(err)))
	}
	return ""
}

// ReplaceEarlierKeyProcess is ReplaceEarlierKeyProcess for the vault and configuration of s, right after a
// passphrase unlocked the vault in this run. It does nothing where this platform runs no vault process or s
// has no vault.
func (s *Service) ReplaceEarlierKeyProcess(ctx context.Context) (int, vaultproc.Status, error) {
	v := s.vault()
	if !s.processOK || v == nil {
		return 0, vaultproc.Status{}, nil
	}
	path, err := filepath.Abs(s.Path())
	if err != nil {
		return 0, vaultproc.Status{}, err
	}
	return ReplaceEarlierKeyProcess(ctx, path, v)
}

// FollowKeyMove is Service.ReplaceEarlierKeyProcess told for the surface: "" when no process was replaced, a
// notice with the ids when one was, or the redacted warning, which starts with "warning: " and carries no
// secret value.
func (s *Service) FollowKeyMove(ctx context.Context) string {
	return s.redact(KeyMoveNotice(s.ReplaceEarlierKeyProcess(ctx)))
}

// KeyMoveNotice tells the outcome of ReplaceEarlierKeyProcess: "" when no process was replaced, otherwise
// which one was locked and which one holds the vault now, or a warning when no new one started.
func KeyMoveNotice(ended int, status vaultproc.Status, err error) string {
	switch {
	case ended == 0 && err == nil:
		return ""
	case ended == 0:
		return fmt.Sprintf("warning: the vault process that holds the vault's key from before it moved to a "+
			"post-quantum key could not be locked: %s; %s", err, secret.EndVaultProcess(err))
	case err != nil:
		return fmt.Sprintf("warning: locked the vault process (pid %d), which held the vault's key from before "+
			"it moved to a post-quantum key, but no new one started: %s; %s", ended, err,
			secret.VaultProcessRemedy(err))
	}
	return fmt.Sprintf("locked the vault process (pid %d), which held the vault's key from before it moved to "+
		"a post-quantum key; the vault is unlocked in a new one (pid %d)", ended, status.PID)
}
