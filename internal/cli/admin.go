package cli

import (
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// checkInteractive reports whether a person can be at this process's terminal. requireAdmin and
// requireAdminTerminal call it instead of kitvault.Interactive directly, so a test can simulate a terminal's
// presence, or its absence, without opening a real one. A real run always leaves it at kitvault.Interactive,
// exactly the rule 'qconnect vault' itself uses for ReadPassphrase and ReadConfirm.
var checkInteractive = kitvault.Interactive

// requireAdminTerminal is the half of the admin check that every CLI management command needs: a person
// has to be at an interactive terminal, checked before the command reads a secret from standard input,
// opens a file, or touches the credential store or the vault. 'qconnect vault passphrase'
// calls only this, because asking for and verifying the vault's current passphrase is already the first
// thing it does; asking again through requireAdmin would ask the same question twice.
func requireAdminTerminal() error {
	if !checkInteractive() {
		return &UsageError{&application.AdminRequiredError{}}
	}
	return nil
}

// requireAdmin is the admin check every other CLI management command runs before it has any effect:
// storing or removing a credential's secret of any type, keyring included, and switching the vault's
// encryption on or carrying credentials.yaml into it with 'qconnect vault migrate'. It refuses a command with
// no interactive terminal outright, the same way requireAdminTerminal does, and, only once a vault exists
// and is encrypted, additionally asks for its passphrase on the terminal and unlocks it: a wrong passphrase
// aborts before the command's own effect, and a right one leaves the vault unlocked for the rest of this
// process, so the write that follows goes straight into it instead of a pending entry nobody has opened yet.
//
// This runs for every management command whatever credential it targets, because the vault's passphrase
// here is proof of an admin session, not merely the key to one particular secret. 'vault status', 'vault
// unlock', and 'vault lock' are not management commands and run neither check: status shows no secret,
// unlock asks for the passphrase itself, and lock only takes access away. Nor does the hidden 'vault
// serve', which 'vault unlock' starts without a terminal.
//
// The proof it returns is what a core function demands. The passphrase is asked for once in a run: while the
// vault stays unlocked, a later check returns the same proof.
func requireAdmin(opts *Options) (manage.AdminProof, error) {
	var none manage.AdminProof
	if err := requireAdminTerminal(); err != nil {
		return none, err
	}
	secrets, err := opts.resolver()
	if err != nil {
		return none, err
	}
	v := secrets.Vault()
	proof, locked, err := manage.BeginAdmin(v)
	if err != nil {
		return none, classifyUserError(err)
	}
	if proof.Granted() {
		return proof, nil
	}
	if !locked && opts.admin.Granted() {
		return opts.admin, nil
	}

	passphrase, err := readVaultPassphrase("vault passphrase: ")
	if err != nil {
		if errors.Is(err, vault.ErrNoTerminal) {
			return none, &UsageError{&application.AdminRequiredError{}}
		}
		return none, err
	}
	if proof, err = manage.VerifyAdmin(v, passphrase); err != nil {
		if errors.Is(err, manage.ErrWrongPassphrase) {
			return none, &UsageError{err}
		}
		return none, classifyUserError(err)
	}
	opts.admin = proof
	if locked && vaultProcessSupported {
		followKeyMove(opts, v)
	}
	return proof, nil
}
