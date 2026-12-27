package vault

import (
	"errors"
	"fmt"
	"os"
	"slices"
)

var (
	// ErrNothingToStartOver reports StartOver without a vault.
	ErrNothingToStartOver = errors.New("there is no vault to set aside; 'qconnect vault encrypt' makes a new one")
	// ErrStartOverInterrupted reports a vault a StartOver that was cut short moved only in part.
	ErrStartOverInterrupted = errors.New("starting over with an empty vault was interrupted, so the vault cannot be " +
		"opened; a person finishes it with 'qconnect vault start-over', and nothing is lost")
	// ErrVaultReplaced reports a StartOver, or the restore of a Checkpoint, that found another vault once it was its
	// turn.
	ErrVaultReplaced = errors.New("another program replaced the vault meanwhile, perhaps by starting over; " +
		"the vault there is now stays as it is")
	errKeyGone = errors.New("the vault was replaced since it was unlocked here, so nothing was changed; lock it and " +
		"unlock it again")
)

// CanStartOver returns nil where StartOver has an encrypted vault to set aside or an interrupted move to finish,
// ErrNoPassphrase for a vault without a passphrase, whose secrets Encrypt keeps, and ErrNothingToStartOver where
// there is none. It changes nothing.
func (v *Vault) CanStartOver() error {
	// This value may hold a key the files on disk no longer belong to.
	disk := newAt(v.dir)
	state, err := disk.State()
	switch {
	case err != nil:
		return err
	case state == StateUnencrypted:
		return ErrNoPassphrase
	case state == StateLocked:
		return disk.checkMovable()
	}
	missing, err := disk.Missing()
	if err != nil {
		return err
	}
	if missing && !exists(v.dir, earlierPartDir) {
		return ErrNothingToStartOver
	}
	return nil
}

// StartOver moves the encrypted vault, which nobody can open any more, into a directory of its own (see
// EarlierVaults) and makes an empty one with passphrase, held unlocked. It asks for no proof: it opens nothing, and
// the new vault holds no secret, approval, token or setting of the earlier one. Only the machine key is removed.
//
// ended makes sure that no vault process holds the vault; its error keeps the vault where it is. It is called twice:
// before the locks are taken, since a call the process runs may wait for them, and with every writer locked out just
// before the first file moves, since a call may have opened the vault with its machine key meanwhile. A vault another
// program made in between fails with ErrVaultReplaced.
//
// The files move first, the new vault is made next and the directory gets its lasting name last. Cut short
// anywhere, the earlier vault is in place, or whole or in part in the directory earlierPart, and the next StartOver
// goes on; so does whatever makes a vault, once all of it moved. folders are the directories this call named: a
// second one where an interrupted call had made the new vault already, which then is set aside as well.
func (v *Vault) StartOver(passphrase string, ended func() error) (folders []string, err error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	if err := v.CanStartOver(); err != nil {
		return nil, err
	}
	data, err := encodeDocument(v.secretsPath(), newDocument())
	if err != nil {
		return nil, err
	}
	found := v.recipientOnDisk()
	if err := ended(); err != nil {
		return nil, err
	}
	unlock, err := v.lockApprovals()
	if err != nil {
		return nil, err
	}
	defer unlock()
	before := v.EarlierVaults()
	if err := v.moveWhen(func() error {
		if v.recipientOnDisk() != found {
			return ErrVaultReplaced
		}
		if err := v.CanStartOver(); err != nil {
			return err
		}
		return ended()
	}); err != nil {
		return nil, err
	}
	v.Forget()
	if err := v.kv.Create(passphrase, data); err != nil {
		return nil, fmt.Errorf("the earlier vault is moved, but the new one could not be made; start over again: %w", err)
	}
	v.authorize(passphrase)
	// The proof lets RemovePlainCopies delete copies whose secrets the vault holds, which this one does not.
	v.proven.Store(false)
	if err := v.keepEarlierPart(v.earlierPart()); err != nil {
		return nil, fmt.Errorf("the new vault is made and the earlier one is whole in %s: %w", v.earlierPart(), err)
	}
	for _, dir := range v.EarlierVaults() {
		if !slices.Contains(before, dir) {
			folders = append(folders, dir)
		}
	}
	return folders, nil
}

// recipientOnDisk tells vaults apart; it is "" where none can be read, as while one is moved only in part.
func (v *Vault) recipientOnDisk() string {
	recipient, err := newAt(v.dir).Recipient()
	if err != nil {
		return ""
	}
	return recipient
}

// checkKeyOnDisk refuses to seal a file for the key this value holds once the vault on disk has another one, such as
// after another process started over. The caller holds the lock of lockApprovals.
func (v *Vault) checkKeyOnDisk() error {
	if held, err := v.Recipient(); err != nil || held != v.recipientOnDisk() {
		return errors.Join(err, errKeyGone)
	}
	return nil
}

// moveWhen runs moveEarlier under the write lock once ready agrees.
func (v *Vault) moveWhen(ready func() error) error {
	unlock, err := v.lockFile(writeLockFile)
	if err != nil {
		return err
	}
	defer unlock()
	if err := ready(); err != nil {
		return err
	}
	return v.moveEarlier()
}

// finishingMove runs create, which makes a vault with passphrase where there is none. Where a StartOver was cut short
// after its move it finishes that too, so the earlier vault gets its directory and nothing of it is written over.
func (v *Vault) finishingMove(passphrase string, create func() error) error {
	if !exists(v.dir, earlierPartDir) {
		if err := create(); err != nil {
			return err
		}
		v.authorize(passphrase)
		return nil
	}
	unlock, err := v.lockApprovals()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.moveWhen(func() error {
		// A StartOver under way until now may have made its vault.
		state, err := newAt(v.dir).State()
		if err == nil && state != StateAbsent {
			err = ErrExists
		}
		return err
	}); err != nil {
		return err
	}
	if err := create(); err != nil {
		return err
	}
	v.authorize(passphrase)
	v.proven.Store(false) // as in StartOver
	// The vault is made; a directory that keeps its temporary name gets the lasting one from the next move.
	_ = v.keepEarlierPart(v.earlierPart())
	return nil
}

// explainMove names an interrupted StartOver where it is why a file of the vault is missing.
func (v *Vault) explainMove(err error) error {
	if errors.Is(err, os.ErrNotExist) && exists(v.dir, earlierPartDir) && !exists(v.dir, recipientFile) {
		return ErrStartOverInterrupted
	}
	return err
}
