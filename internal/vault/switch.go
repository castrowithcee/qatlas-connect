package vault

import (
	"errors"
	"fmt"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// ErrAlreadyEncrypted reports that Encrypt was called on a vault that already is one.
var ErrAlreadyEncrypted = errors.New("the vault is already encrypted")

// ErrExists reports that Create found a vault, or files of one, already there.
var ErrExists = kitvault.ErrExists

// Encrypt turns an absent or unencrypted vault into an encrypted one: it generates a fresh key pair, wraps
// the private key with passphrase, and encrypts whatever document already exists, or an empty one for a
// vault that did not exist yet. The plaintext document is removed only once the encrypted one is complete. Files
// of an earlier key beside it are kept in a directory of their own; see EarlierVaults.
// Called on a vault that is already encrypted, it changes nothing and reports ErrAlreadyEncrypted; 'qconnect
// vault passphrase' is the way to change the passphrase of one.
func (v *Vault) Encrypt(passphrase string) error {
	if passphrase == "" {
		return ErrEmptyPassphrase
	}
	state, err := v.State()
	if err != nil {
		return err
	}
	switch state {
	case StateLocked, StateUnlocked:
		return ErrAlreadyEncrypted
	case StateAbsent:
		return v.createEmpty(passphrase)
	}
	if err := v.encryptPlain(passphrase); err != nil {
		return err
	}
	v.authorize(passphrase)
	return nil
}

// encryptPlain encrypts the unencrypted vault, after moving what is left of an earlier encrypted one aside; see
// setAside.
func (v *Vault) encryptPlain(passphrase string) error {
	unlock, err := v.lockApprovals()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.setAside(); err != nil {
		return err
	}
	return mapDocumentErr(v.kv.Encrypt(passphrase))
}

// requireEncrypted fails with ErrNotEncrypted for a vault that has no passphrase.
func (v *Vault) requireEncrypted() error {
	state, err := v.State()
	if err != nil {
		return err
	}
	if state != StateLocked && state != StateUnlocked {
		return ErrNotEncrypted
	}
	return nil
}

// ChangePassphrase wraps the vault's key with a new passphrase after verifying the old one fresh against
// key.age, never from a passphrase cached earlier in the process. The key pair, the recipient and every
// stored secret stay as they were: only key.age changes, and a machine key in use, which the kit leaves valid,
// is replaced, for which a vault locked here is unlocked with the new passphrase. A vault whose machine key a
// lock removed gets none.
func (v *Vault) ChangePassphrase(oldPassphrase, newPassphrase string) error {
	if newPassphrase == "" {
		return ErrEmptyPassphrase
	}
	state, err := v.State()
	if err != nil {
		return err
	}
	if state != StateLocked && state != StateUnlocked {
		return ErrNotEncrypted
	}
	kept := v.KeepsMachineKey()
	if err := v.kv.ChangePassphrase(oldPassphrase, newPassphrase); err != nil {
		return err
	}
	if state == StateUnlocked {
		v.proven.Store(true)
		// The key pair stays, so this process keeps it and takes the document as it is on disk now: an
		// update that changes nothing still holds what it read under the write lock.
		_, _ = v.kv.Update(func([]byte, []kitvault.Pending) ([]byte, []string, error) {
			return nil, nil, kitvault.ErrNoChange
		})
		return changedWithoutMachineKey(v.syncMachineKey(kept))
	}
	if !kept {
		return nil
	}
	if _, err = v.unlock(newPassphrase); err == nil {
		err = v.syncMachineKey(true)
	}
	return changedWithoutMachineKey(err)
}

// ErrMachineKeyNotRenewed reports a passphrase that did change while its machine key could not be replaced.
var ErrMachineKeyNotRenewed = errors.New("the passphrase is changed, but the machine key could not be replaced")

// changedWithoutMachineKey tells that the passphrase did change when its machine key could not be replaced.
func changedWithoutMachineKey(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrMachineKeyNotRenewed, err)
}

// VerifyPassphrase checks passphrase against the vault's key.age and recipient without any side effect: no
// document is read, no pending entry is merged, and what this process holds is neither consulted nor
// replaced. Called on a vault that is not encrypted, it reports ErrNotEncrypted.
func (v *Vault) VerifyPassphrase(passphrase string) error {
	if err := v.requireEncrypted(); err != nil {
		return err
	}
	err := v.kv.VerifyPassphrase(passphrase)
	if err == nil {
		v.proven.Store(true)
	}
	return err
}
