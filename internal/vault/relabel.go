package vault

import (
	"errors"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// The labels settings.age and tokens.age were authenticated with before the rename. A later release writes
// the current ones, but only when it changes the file, and moving the vault to a hybrid key encrypts both
// files again with the check value they have, so a file nobody changed since still carries one. Only Relabel
// accepts them; every other read takes such a file as one the vault did not write.
const (
	formerSettingsMACLabel = "qatlas vault settings v1"
	formerTokenMACLabel    = "qatlas agent tokens v1"
)

// Relabel writes settings.age and tokens.age of the vault unlocked in this process anew with a check value
// under the current label, each only where its check value holds under the former one, and leaves everything
// else alone. It runs once a process gets the vault's key, before anything reads the files.
func (v *Vault) Relabel() error {
	key, err := v.identity()
	if err != nil {
		return err
	}
	if settings, tokens := v.formerlyLabelled(key); settings == nil && tokens == nil {
		return nil
	}
	unlock, err := v.lockApprovals()
	if err != nil {
		return err
	}
	defer unlock()
	// Read again, since another process may have written either file meanwhile.
	settings, tokens := v.formerlyLabelled(key)
	var failed []error
	if settings != nil {
		failed = append(failed, v.sealSettings(key, *settings))
	}
	if tokens != nil {
		failed = append(failed, v.writeTokens(tokens))
	}
	return errors.Join(failed...)
}

// formerlyLabelled returns the content of settings.age and of tokens.age, each nil unless its check value holds
// under the former label.
func (v *Vault) formerlyLabelled(key *kitvault.Key) (*settingsDocument, []Token) {
	tokens, err := v.tokensUnder(formerTokenMACLabel)
	if err != nil {
		tokens = nil
	}
	settings, schema, err := readSettings(v.dir, key, formerSettingsMACLabel)
	if err != nil || schema == 0 {
		return nil, tokens
	}
	doc := documentOf(settings)
	if schema == 1 {
		// It stays a file that holds the update behaviour alone; see SettingsCurrent.
		doc = settingsDocument{Schema: 1, UpdateHandover: doc.UpdateHandover}
	}
	return &doc, tokens
}
