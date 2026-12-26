package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func newVaultRecoveryKeyCommand(opts *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recovery-key",
		Short: "Create or remove the recovery key for a forgotten passphrase",
		Long: "The recovery key sets a new passphrase when the current one is forgotten, with 'qconnect vault\n" +
			"passphrase --recovery-key'. It serves nothing else: it neither unlocks the vault for a call nor\n" +
			"stands in for the passphrase of another command. Keep it apart from this device, such as on paper\n" +
			"or in a password manager: whoever has it and the vault's files can read every secret.\n\n" +
			"Both commands ask for the vault's passphrase on the terminal. Without a terminal and with --agent\n" +
			"they fail with admin-required.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "create",
			Short: "Create the recovery key, or replace it, and show it once",
			Long: "Asks for the vault's passphrase, creates a recovery key, and shows it exactly once, on the\n" +
				"terminal itself and never on standard output or in a machine format. A vault that has one gets a\n" +
				"new one; the earlier one opens nothing any more. A change of the passphrase keeps it valid.",
			Args: noArgs,
			RunE: func(c *cobra.Command, _ []string) error { return runVaultRecoveryKeyCreate(c, opts) },
		},
		&cobra.Command{
			Use:   "remove",
			Short: "Remove the recovery key",
			Long: "Asks for the vault's passphrase and removes the recovery key, which opens nothing any more. After\n" +
				"that a forgotten passphrase loses every secret in the vault, and only 'qconnect vault start-over' helps,\n" +
				"which begins with an empty one.",
			Args: noArgs,
			RunE: func(c *cobra.Command, _ []string) error { return runVaultRecoveryKeyRemove(c, opts) },
		},
	)
	return cmd
}

func runVaultRecoveryKeyCreate(c *cobra.Command, opts *Options) error {
	v, err := encryptedVaultOfPerson(opts)
	if err != nil {
		return err
	}
	if v.HasRecoveryKey() {
		printNote(c, "qconnect: the vault already has a recovery key; it opens nothing any more once the new one is made")
	}
	var key string
	if err := changeRecoveryKey(c, opts, v, func(ctx context.Context, svc *manage.Service, passphrase string) (
		notice string, err error) {
		key, notice, err = svc.NewRecoveryKey(ctx, passphrase)
		return notice, err
	}); err != nil {
		return err
	}
	opts.Redactor.Add(key)

	// The question reaches the controlling terminal alone, also where the output of the command is redirected.
	kept, err := readVaultConfirm("\nrecovery key, shown only this once:\n\n    " + key + "\n\n" +
		"Keep it apart from this device. If you forget the passphrase, 'qconnect vault passphrase\n" +
		"--recovery-key' sets a new one with it.\n\nhave you stored it? [y/N] ")
	const again = "run 'qconnect vault recovery-key create' again for a new one"
	if err != nil {
		return errors.New("the recovery key was created, but could not be shown on the terminal; " + again)
	}
	if !kept {
		fmt.Fprintln(c.OutOrStdout(), "the vault has a recovery key that is not shown again; if you did not store it, "+again)
		return nil
	}
	fmt.Fprintln(c.OutOrStdout(), "the vault has a recovery key")
	return nil
}

func runVaultRecoveryKeyRemove(c *cobra.Command, opts *Options) error {
	v, err := encryptedVaultOfPerson(opts)
	if err != nil {
		return err
	}
	had := v.HasRecoveryKey()
	// Without one it still runs: a copy of the key file in the backups may be left.
	if err := changeRecoveryKey(c, opts, v, func(ctx context.Context, svc *manage.Service, passphrase string) (string, error) {
		return svc.RemoveRecoveryKey(ctx, passphrase)
	}); err != nil {
		return err
	}
	if !had {
		fmt.Fprintln(c.OutOrStdout(), "the vault has no recovery key, so there is nothing to remove")
		return nil
	}
	fmt.Fprintln(c.OutOrStdout(), "the recovery key is removed")
	return nil
}

// changeRecoveryKey asks for the passphrase and runs change with it.
func changeRecoveryKey(c *cobra.Command, opts *Options, v *vault.Vault,
	change func(ctx context.Context, svc *manage.Service, passphrase string) (notice string, err error)) error {
	path, err := absConfigPath(opts)
	if err != nil {
		return err
	}
	passphrase, err := readVaultPassphrase("vault passphrase: ")
	if errors.Is(err, vault.ErrNoTerminal) {
		return &UsageError{&application.AdminRequiredError{}}
	}
	if err != nil {
		return err
	}
	notice, err := change(contextOrBackground(c.Context()), vaultService(opts, config.NewStore(path), v), passphrase)
	printNote(c, withQatlasPrefix(notice))
	if errors.Is(err, vault.ErrWrongPassphrase) {
		return wrongPassphrase(v, err)
	}
	return classifyUserError(err)
}

// recoveryKeyMark starts every recovery key, which is an age identity.
const recoveryKeyMark = "AGE-SECRET-KEY-"

// redactRecoveryKeys keeps a recovery key typed as an argument, where none belongs, out of the diagnostic that
// quotes the argument.
func redactRecoveryKeys(opts *Options, args []string) {
	for _, arg := range args {
		if i := strings.Index(strings.ToUpper(arg), recoveryKeyMark); i >= 0 && i < len(arg) {
			opts.Redactor.Add(arg[i:])
		}
	}
}

// recoveryKeyText is how the status names whether the vault has a recovery key.
func recoveryKeyText(has bool) string {
	if has {
		return "present"
	}
	return "none"
}

// noRecoveryKeyNote names the command that makes a recovery key.
const noRecoveryKeyNote = "qconnect: the new vault has no recovery key; run 'qconnect vault recovery-key create' to " +
	"make one, or a forgotten passphrase loses every secret in it"

// hintRecoveryKey returns what to run once a command is done that may give v its first passphrase: it then
// prints noRecoveryKeyNote.
func hintRecoveryKey(c *cobra.Command, v *vault.Vault) func() {
	if before, _, _ := manage.AdminRequired(v); before {
		return func() {}
	}
	return func() {
		if after, _, err := manage.AdminRequired(v); after && err == nil {
			printNote(c, noRecoveryKeyNote)
		}
	}
}
