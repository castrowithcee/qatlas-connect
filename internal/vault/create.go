package vault

import (
	"os"
	"path/filepath"
)

// Missing reports that nothing of a vault exists. A file left of one, such as a document whose key is gone,
// counts as a vault, so that it is never written over; what an interrupted StartOver began to write does not.
func (v *Vault) Missing() (bool, error) {
	state, err := v.State()
	if err != nil || state != StateAbsent {
		return false, err
	}
	if v.createCutShort(v.earlierPart()) {
		return true, nil
	}
	for _, name := range earlierNames() {
		_, err := os.Lstat(filepath.Join(v.dir, name))
		if !isNotExist(err) {
			return false, err
		}
	}
	return true, nil
}

// Create makes an empty encrypted vault where nothing of one exists, and holds it unlocked. A vault that
// exists, also one another process just made, stays as it is.
func (v *Vault) Create(passphrase string) error {
	if passphrase == "" {
		return ErrEmptyPassphrase
	}
	missing, err := v.Missing()
	if err != nil {
		return err
	}
	if !missing {
		return ErrExists
	}
	return v.createEmpty(passphrase)
}

// createEmpty relies on the kit to refuse, under its write lock, a vault that appeared meanwhile.
func (v *Vault) createEmpty(passphrase string) error {
	data, err := encodeDocument(v.secretsPath(), newDocument())
	if err != nil {
		return err
	}
	if err := v.finishingMove(func() error { return v.kv.Create(passphrase, data) }); err != nil {
		return err
	}
	v.authorize(passphrase)
	return nil
}
