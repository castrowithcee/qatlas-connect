package vault

import (
	"errors"
	"os"
	"path/filepath"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// RecoveryKeyFile holds the vault's private key encrypted to its recovery key, which a person keeps and nothing
// on this device stores. Like MachineKeyFile no backup of the vault's files carries it, so none puts back a
// recovery key that was replaced or removed since.
const RecoveryKeyFile = "recovery.age"

var (
	// ErrWrongRecoveryKey reports a recovery key that does not open the vault, also one replaced since.
	ErrWrongRecoveryKey = kitvault.ErrWrongRecoveryKey
	// ErrNoRecoveryKey reports a vault without a recovery key.
	ErrNoRecoveryKey = errors.New("the vault has no recovery key")
)

// HasRecoveryKey reports whether the vault has a recovery key. It needs no passphrase.
func (v *Vault) HasRecoveryKey() bool {
	_, err := os.Lstat(filepath.Join(v.dir, RecoveryKeyFile))
	return err == nil
}

// NewRecoveryKey gives the vault a new recovery key and returns it, the only time anything does. An earlier one
// opens nothing any more. The passphrase is verified in every case, also for a vault open in this process; a
// locked vault is unlocked with it.
func (v *Vault) NewRecoveryKey(passphrase string) (string, error) {
	if err := v.open(passphrase); err != nil {
		return "", err
	}
	key, err := v.kv.NewRecoveryKey()
	return key, mapDocumentErr(err)
}

// RemoveRecoveryKey takes the vault's recovery key away, with the passphrase as NewRecoveryKey takes it. A vault
// without one stays as it is.
func (v *Vault) RemoveRecoveryKey(passphrase string) error {
	if err := v.open(passphrase); err != nil {
		return err
	}
	return mapDocumentErr(v.kv.RemoveRecoveryKey())
}

// open unlocks the locked vault with passphrase, or verifies it for one unlocked in this process already.
func (v *Vault) open(passphrase string) error {
	state, err := v.State()
	if err != nil {
		return err
	}
	if state == StateLocked {
		_, err = v.unlock(passphrase)
		return err
	}
	return v.VerifyPassphrase(passphrase)
}

// ResetPassphrase is ChangePassphrase for a person who forgot the passphrase and has the recovery key, which
// stays valid. It opens nothing for this value: the vault stays locked where it was, and the recovery key proves
// nobody for approving.
func (v *Vault) ResetPassphrase(recoveryKey, newPassphrase string) error {
	if newPassphrase == "" {
		return ErrEmptyPassphrase
	}
	if err := v.requireEncrypted(); err != nil {
		return err
	}
	kept := v.KeepsMachineKey()
	if err := v.kv.ResetPassphrase(recoveryKey, newPassphrase); err != nil {
		if errors.Is(err, kitvault.ErrNoKey) {
			return ErrNoRecoveryKey
		}
		return err
	}
	if !kept {
		return nil
	}
	// A new machine key needs the vault open, which must not reach the caller's value.
	opened := newAt(v.dir)
	defer opened.Forget()
	_, err := opened.unlock(newPassphrase)
	if err == nil {
		err = opened.syncMachineKey(true)
	}
	return changedWithoutMachineKey(err)
}
