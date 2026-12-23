package vault

import (
	"errors"
	"sort"
	"time"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// The prompts a PassphraseFunc is asked with. An implementation may show its own text instead; these are
// the default an interactive terminal prompt uses.
const (
	unlockPrompt = "vault passphrase: "
	createPrompt = "passphrase to encrypt the new vault: "
)

// Get returns the secret of one credential role. It reports the state the vault was in while answering,
// which becomes StateUnlocked once a locked vault was opened to answer it. ask is asked for the passphrase
// only when the vault is encrypted and locked; a nil ask, or one that returns ErrNoTerminal, leaves the
// vault locked and reports that error. An unencrypted vault fails with ErrNoPassphrase. found is false when
// the vault holds nothing for the pair, which is not itself an error.
func (v *Vault) Get(name, role string, ask PassphraseFunc) (value string, found bool, state State, err error) {
	state, err = v.State()
	if err != nil {
		return "", false, state, err
	}
	switch state {
	case StateAbsent:
		return "", false, state, nil
	case StateLocked:
		if err := v.ensureUnlocked(ask); err != nil {
			return "", false, StateLocked, err
		}
		state = StateUnlocked
	}
	doc, err := v.load()
	if err != nil {
		return "", false, state, err
	}
	value, found = roleOf(doc, name, role)
	return value, found, state, nil
}

func roleOf(doc *document, name, role string) (string, bool) {
	entry, ok := doc.byName(name)
	if !ok {
		return "", false
	}
	value, ok := entry.Roles[role]
	return value, ok
}

// Set stores the secret of one credential role, creating the vault when this is its first secret. offer is
// asked for a passphrase only then; an empty passphrase, or a nil offer, fails with ErrPassphraseRequired and
// writes nothing.
// While the vault is encrypted and locked, Set never needs the passphrase: it writes a pending entry,
// encrypted to the vault's public recipient, which is merged in on the next unlock. An unencrypted vault
// fails with ErrNoPassphrase and takes nothing, whatever offer says.
func (v *Vault) Set(name, role, value string, offer PassphraseFunc) error {
	_, err := v.SetUndoable(name, role, value, offer)
	return err
}

// SetUndoable is Set that also returns undo, which takes back this call alone: the role gets its previous
// value again, or is removed when it had none, unless another writer changed it since, and a pending entry
// this call queued is removed again. Undoing needs no passphrase: an encrypted, locked vault is only ever
// touched by removing the pending entry this call wrote, and the kit restores any other without it. A vault
// this call created stays, and its undo works after Forget too. undo is nil when err is not.
func (v *Vault) SetUndoable(name, role, value string, offer PassphraseFunc) (undo func() error, err error) {
	return v.SetUndoableWithID(name, "", role, value, offer)
}

// SetUndoableWithID is SetUndoable that also records credentialID, the config id of the credential, in the
// entry, or in the pending entry of a locked vault. An id the entry already has is kept; an empty
// credentialID records nothing.
func (v *Vault) SetUndoableWithID(name, credentialID, role, value string, offer PassphraseFunc) (undo func() error, err error) {
	state, err := v.State()
	if err != nil {
		return nil, err
	}
	switch state {
	case StateAbsent:
		if offer == nil {
			return nil, ErrPassphraseRequired
		}
		passphrase, err := offer(createPrompt)
		if err != nil {
			return nil, err
		}
		if passphrase == "" {
			return nil, ErrPassphraseRequired
		}
		undo, err := v.create(passphrase, name, credentialID, role, value)
		if errors.Is(err, kitvault.ErrExists) {
			// Another process created the vault since State looked; the value goes into that one.
			return v.SetUndoableWithID(name, credentialID, role, value, nil)
		}
		if err != nil {
			return nil, err
		}
		return undo, nil
	case StateLocked:
		pending, err := v.addPending(name, credentialID, map[string]string{role: value})
		if err != nil {
			return nil, err
		}
		return func() error { return v.kv.RemovePending(pending) }, nil
	}
	undo, _, err = v.update(func(doc *document) (bool, error) {
		doc.setRole(name, credentialID, role, value, time.Now().UTC())
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return undo, nil
}

// RecordCredentialIDs records ids, the config id of each credential by name, in the vault entry of that name
// where the entry has none yet. It creates no entry and changes no secret. An encrypted, locked vault takes
// each id as a pending write instead, which needs no passphrase and is merged on the next unlock; an absent
// vault is left alone, and an unencrypted one fails with ErrNoPassphrase. It reports how many ids it recorded
// or queued, and undo, which takes back this call alone without a passphrase: byte for byte while nobody
// wrote the vault since, otherwise only what this call changed and nobody changed since, or the pending
// entries it queued removed. undo is nil when err is not.
func (v *Vault) RecordCredentialIDs(ids map[string]string) (recorded int, undo func() error, err error) {
	unchanged := func() error { return nil }
	state, err := v.State()
	if err != nil {
		return 0, nil, err
	}
	switch state {
	case StateAbsent:
		return 0, unchanged, nil
	case StateLocked:
		var written []string
		remove := func() error {
			var failed error
			for _, name := range written {
				if err := v.kv.RemovePending(name); err != nil {
					failed = err
				}
			}
			return failed
		}
		names := make([]string, 0, len(ids))
		for name, id := range ids {
			if id != "" {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			pending, err := v.addPending(name, ids[name], nil)
			if err != nil {
				_ = remove()
				return 0, nil, err
			}
			written = append(written, pending)
		}
		return len(written), remove, nil
	}
	count := 0
	undo, wrote, err := v.update(func(doc *document) (bool, error) {
		count = len(doc.recordCredentialIDs(ids))
		return count > 0, nil
	})
	if err != nil {
		return 0, nil, err
	}
	if !wrote {
		return 0, unchanged, nil
	}
	return count, undo, nil
}

// Delete removes one credential role from the vault and reports whether it was there. Deleting from an
// encrypted, locked vault needs the passphrase the same way Get does, because the entry to remove is inside
// secrets.age. An unencrypted vault fails with ErrNoPassphrase.
func (v *Vault) Delete(name, role string, ask PassphraseFunc) (bool, error) {
	state, err := v.State()
	if err != nil {
		return false, err
	}
	switch state {
	case StateAbsent:
		return false, nil
	case StateLocked:
		if err := v.ensureUnlocked(ask); err != nil {
			return false, err
		}
	}
	_, wrote, err := v.update(func(doc *document) (bool, error) {
		return doc.deleteRole(name, role), nil
	})
	return wrote, err
}

// ensureUnlocked opens a locked vault with the passphrase ask supplies, and caches the result. It is a
// no-op once the vault is already unlocked in this process.
func (v *Vault) ensureUnlocked(ask PassphraseFunc) error {
	if state, err := v.State(); err != nil || state == StateUnlocked {
		return err
	}
	if ask == nil {
		return ErrNoTerminal
	}
	passphrase, err := ask(unlockPrompt)
	if err != nil {
		return err
	}
	_, err = v.unlock(passphrase)
	return err
}

// Unlock opens an encrypted, locked vault with passphrase, merges every pending entry into it, and caches
// the result for the rest of this process. It reports how many pending entries were merged. Called on a
// vault that is not locked, it does nothing and reports zero: there is nothing to unlock.
func (v *Vault) Unlock(passphrase string) (merged int, err error) {
	state, err := v.State()
	if err != nil {
		return 0, err
	}
	if state != StateLocked {
		return 0, nil
	}
	return v.unlock(passphrase)
}

// unlock opens the locked vault with passphrase, which a person gave, keeps the proof of it for approving, and,
// when this unlock moved the vault from its X25519 key (see keepEarlier), takes over the approvals an earlier
// release kept in secrets.age. A takeover that fails changes nothing: those approvals keep holding in this
// process, the next change of an approval here tries again, and so does the next unlock while the key file
// could not be moved. It also takes a machine key away that the vault's settings do not keep, or that a
// lock removed; it makes none (see UnlockForVaultProcess).
func (v *Vault) unlock(passphrase string) (merged int, err error) {
	v.merged.Store(0)
	admin, err := proofOf(v.kv, passphrase)
	if err != nil {
		return 0, mapDocumentErr(err)
	}
	v.setAdmin(admin)
	v.proven.Store(true)
	v.keepEarlier()
	if doc, err := v.load(); err == nil && len(doc.Approvals) > 0 {
		_ = v.changeApprovals(func(*document, map[string]Approval) error { return v.adoptApprovals() })
	}
	// A machine key that cannot be removed now is removed by the next unlock; the unlock itself stands.
	_ = v.syncMachineKey(false)
	return int(v.merged.Load()), nil
}

// create makes the vault's first entry, and with it the vault itself, in one write, encrypted to a freshly
// generated key. Its undo takes the entry out again
// where nobody changed it since and leaves the vault. It fails with the kit's ErrExists when another process
// created the vault in the meantime.
func (v *Vault) create(passphrase, name, credentialID, role, value string) (func() error, error) {
	doc := newDocument()
	doc.setRole(name, credentialID, role, value, time.Now().UTC())
	data, err := encodeDocument(v.secretsPath(), doc)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	kitUndo, err := v.kv.CreateWithUndo(passphrase, data)
	if err != nil {
		return nil, mapDocumentErr(err)
	}
	v.authorize(passphrase)
	return func() error { return mapDocumentErr(kitUndo()) }, nil
}
