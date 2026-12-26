package manage

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The refusals of ResetPassphrase a surface words itself.
var (
	ErrNoRecoveryKey    = vault.ErrNoRecoveryKey
	ErrWrongRecoveryKey = vault.ErrWrongRecoveryKey
	// ErrMachineKeyNotRenewed comes with a passphrase that did change.
	ErrMachineKeyNotRenewed = vault.ErrMachineKeyNotRenewed
)

// NewRecoveryKey gives the vault of s, also one just created, a new recovery key in place of an earlier one,
// which opens nothing any more. key is the only copy: the surface shows it to the person once and neither logs
// nor stores it. An admin session is not enough for a key that sets a new passphrase, so this takes the
// passphrase itself and leaves the vault unlocked with it, as VerifyAdmin does. notice is what to tell the
// person besides, redacted, "" for nothing. It derives a key, so a surface runs it off its event loop.
func (s *Service) NewRecoveryKey(ctx context.Context, passphrase string) (key, notice string, err error) {
	notice, err = s.changeRecoveryKey(ctx, func(v *vault.Vault) (err error) {
		key, err = v.NewRecoveryKey(passphrase)
		return err
	})
	return key, notice, err
}

// RemoveRecoveryKey takes the recovery key of the vault of s away, with the passphrase and notice of
// NewRecoveryKey. A vault without one stays as it is.
func (s *Service) RemoveRecoveryKey(ctx context.Context, passphrase string) (notice string, err error) {
	return s.changeRecoveryKey(ctx, func(v *vault.Vault) error { return v.RemoveRecoveryKey(passphrase) })
}

func (s *Service) changeRecoveryKey(ctx context.Context, change func(*vault.Vault) error) (notice string, err error) {
	v := s.vault()
	if v == nil {
		return "", ErrNoVault
	}
	_, locked, err := AdminRequired(v)
	if err != nil {
		return "", err
	}
	if err = change(v); locked {
		// The unlock may have moved the vault to a hybrid key, also where the change failed after it.
		notice = s.FollowKeyMove(ctx)
	}
	if err != nil {
		return notice, err
	}
	// A release that does not know the file copied it like any other; such a copy still opens to the earlier key.
	if s.encryptedVaultBeside() != nil {
		notice = joinLines(notice, s.removeCopies([]string{vault.RecoveryKeyFile}, nil).Warning)
	}
	return notice, nil
}

// ResetPassphrase sets a new passphrase for the vault of s with its recovery key, for a person who forgot the
// passphrase. Like a change of the passphrase it first locks the vault process, whatever the key turns out to
// be, and tells so in notice as LockVaultProcess does with why and then. The recovery key stays valid. It gives
// no proof of an admin and leaves the vault locked where it was.
func (s *Service) ResetPassphrase(ctx context.Context, recoveryKey, newPassphrase, why, then string) (notice string, err error) {
	v := s.vault()
	switch {
	case v == nil:
		return "", ErrNoVault
	case newPassphrase == "":
		return "", ErrEmptyPassphrase
	case !v.HasRecoveryKey():
		return "", ErrNoRecoveryKey
	}
	notice = s.LockVaultProcess(ctx, why, then)
	return notice, v.ResetPassphrase(recoveryKey, newPassphrase)
}

func joinLines(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n" + b
}
