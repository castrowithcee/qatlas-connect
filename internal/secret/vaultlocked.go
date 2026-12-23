package secret

import (
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// VaultLockedError reports that a vault is encrypted and locked, no vault process holds it unlocked, and no
// terminal was attached to ask for its passphrase, or that the vault has no passphrase yet. It is its own
// type, kept apart from MissingSecretError, so it keeps the runtime exit code the process already leaves for a
// locked credential store, rather than the usage exit code a missing secret gets: a locked vault is not a
// configuration problem, and a person who unlocks it and retries needs no configuration change.
//
// Credential and Role name the secret an access was resolving when the vault turned out to be locked; both
// are empty when the locked vault itself, rather than one secret in it, was the target, for example
// 'qconnect vault unlock' run without a terminal.
type VaultLockedError struct {
	Credential string
	Role       string
	// NoPassphrase is set for a vault an earlier release left unencrypted. It opens by setting a passphrase,
	// never by unlocking it.
	NoPassphrase bool
}

// lockedKeptNote names the case of a vault set to stay unlocked that is locked anyway: a lock takes its
// machine key away, so it opens again only with the passphrase.
const lockedKeptNote = "; a vault set to stay unlocked that was locked stays locked until its passphrase is given"

func (e *VaultLockedError) Error() string {
	switch {
	case e.NoPassphrase && e.Credential == "":
		return vault.ErrNoPassphrase.Error()
	case e.NoPassphrase:
		return fmt.Sprintf("cannot read the secret of %s.%s: %v", e.Credential, e.Role, vault.ErrNoPassphrase)
	case e.Credential == "":
		return "the vault is locked, and no terminal is attached to ask for its passphrase" + lockedKeptNote
	}
	return fmt.Sprintf("the vault holding the secret of %s.%s is locked, and no terminal is attached to ask "+
		"for its passphrase%s", e.Credential, e.Role, lockedKeptNote)
}

func (e *VaultLockedError) Unwrap() error {
	if e.NoPassphrase {
		return vault.ErrNoPassphrase
	}
	return nil
}

// closedVault turns the failure of an access to the vault that a person has to open first, by its passphrase
// or by setting one, into the *VaultLockedError of credential and role. Any other error is returned as it is.
func closedVault(credential, role string, err error) error {
	switch {
	case errors.Is(err, vault.ErrNoPassphrase):
		return &VaultLockedError{Credential: credential, Role: role, NoPassphrase: true}
	case errors.Is(err, vault.ErrNoTerminal):
		return &VaultLockedError{Credential: credential, Role: role}
	}
	return err
}
