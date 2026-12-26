package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func newVaultPassphraseCommand(opts *Options) *cobra.Command {
	var useRecoveryKey bool
	cmd := &cobra.Command{
		Use:   "passphrase",
		Short: "Change the vault's passphrase, or set a new one with the recovery key",
		Long: "Asks for the current passphrase once and the new one twice, all on the terminal, and\n" +
			"re-encrypts only key.age with it. Every stored secret, the key pair, and the recipient stay\n" +
			"exactly as they were. A wrong current passphrase, an empty new one, or a mismatch between the\n" +
			"two new entries aborts without touching any file. Run against a vault without a passphrase, it\n" +
			"refuses and says to use 'qconnect vault encrypt' instead. A vault process that holds the vault\n" +
			"unlocked with the old passphrase is locked once all three entries are made, and the command\n" +
			"says so; 'qconnect vault unlock' opens the vault again.\n\n" +
			"With --recovery-key it asks for the recovery key instead of a forgotten current passphrase,\n" +
			"without echo as well, and does the same. The recovery key stays valid; it only sets a new\n" +
			"passphrase and opens the vault for nothing else. 'qconnect vault recovery-key create' makes one.\n" +
			"Where both are lost, 'qconnect vault start-over' begins with an empty vault.\n\n" +
			"Neither the passphrase nor the recovery key is ever an argument, an environment variable, or\n" +
			"standard input. Without a terminal and with --agent the command fails with admin-required.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runVaultPassphrase(c, opts, useRecoveryKey)
		},
	}
	cmd.Flags().BoolVar(&useRecoveryKey, "recovery-key", false,
		"ask for the recovery key instead of the current passphrase, for a forgotten passphrase")
	return cmd
}

func runVaultPassphrase(c *cobra.Command, opts *Options, useRecoveryKey bool) error {
	v, err := encryptedVaultOfPerson(opts)
	if err != nil {
		return err
	}
	prompt := "current vault passphrase: "
	if useRecoveryKey {
		if !v.HasRecoveryKey() {
			return noRecoveryKey()
		}
		prompt = "recovery key: "
	}
	current, err := readVaultPassphrase(prompt)
	if err != nil {
		if errors.Is(err, vault.ErrNoTerminal) {
			return &UsageError{&application.AdminRequiredError{}}
		}
		return err
	}
	if useRecoveryKey {
		opts.Redactor.Add(current)
	}
	next, err := askNewPassphrase("new passphrase: ")
	if err != nil {
		return err
	}

	// A passphrase is changed because the old one should no longer open the vault; a vault process
	// unlocked with it would keep the vault open regardless, so it is locked first.
	const why, then = "before the passphrase changed", "run 'qconnect vault unlock' to unlock the vault again"
	if useRecoveryKey {
		note, err := vaultService(opts, nil, v).ResetPassphrase(contextOrBackground(c.Context()), current, next, why, then)
		defer printNote(c, withQatlasPrefix(note))
		switch {
		case errors.Is(err, manage.ErrNoRecoveryKey):
			return noRecoveryKey()
		case errors.Is(err, manage.ErrWrongRecoveryKey):
			return &UsageError{fmt.Errorf("%w; if you lost it, %s", err, startOverStep)}
		case err != nil:
			return classifyUserError(err)
		}
		fmt.Fprintln(c.OutOrStdout(), "the vault's passphrase is changed; the recovery key stays valid")
		return nil
	}
	defer printNote(c, lockVaultProcess(c.Context(), opts, v, why, then))
	if _, err := manage.ChangePassphrase(v, current, next); err != nil {
		if errors.Is(err, vault.ErrWrongPassphrase) {
			return wrongPassphrase(v, err)
		}
		return classifyUserError(err)
	}
	fmt.Fprintln(c.OutOrStdout(), "the vault's passphrase is changed")
	return nil
}

// encryptedVaultOfPerson is the encrypted vault of a command that asks for the passphrase or the recovery key
// itself, where requireAdmin would ask a second time. It refuses --agent as well as a missing terminal.
func encryptedVaultOfPerson(opts *Options) (*vault.Vault, error) {
	if opts.Agent {
		return nil, &UsageError{&application.AdminRequiredError{}}
	}
	if err := requireAdminTerminal(); err != nil {
		return nil, err
	}
	v, err := vaultOf(opts)
	if err != nil {
		return nil, err
	}
	state, err := v.State()
	if err != nil {
		return nil, classifyUserError(err)
	}
	if state != vault.StateLocked && state != vault.StateUnlocked {
		return nil, &UsageError{errors.New(
			"the vault has no passphrase yet; run 'qconnect vault encrypt' to set one")}
	}
	return v, nil
}

func noRecoveryKey() error {
	return &UsageError{fmt.Errorf("%w; 'qconnect vault recovery-key create' makes one while the passphrase is known; "+
		"if you forgot it, %s", vault.ErrNoRecoveryKey, startOverStep)}
}

// wrongPassphrase is the usage error of the wrong passphrase err, with the way out where v has one.
func wrongPassphrase(v *vault.Vault, err error) error {
	return &UsageError{fmt.Errorf("%w%s", err, forgottenPassphraseHint(v))}
}

// startOverStep names the way out of a passphrase and a recovery key that are both lost.
const startOverStep = "'qconnect vault start-over' begins with an empty vault and keeps the old one"

// forgottenPassphraseHint continues the text about a wrong passphrase of v with the way out.
func forgottenPassphraseHint(v *vault.Vault) string {
	switch {
	case v == nil:
		return ""
	case !v.HasRecoveryKey():
		return "; if you forgot it, " + startOverStep
	}
	return "; if you forgot it, 'qconnect vault passphrase --recovery-key' sets a new one with the recovery key; " +
		"if you lost that too, " + startOverStep
}
