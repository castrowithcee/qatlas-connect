package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/cobracli"
)

func newVaultStartOverCommand(opts *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start-over",
		Short: "Begin with an empty vault when the passphrase and the recovery key are lost",
		Long: "For a vault nobody can open any more. If you still have the recovery key, run 'qconnect vault\n" +
			"passphrase --recovery-key' instead: it sets a new passphrase and keeps everything.\n\n" +
			"You lose every password and key in the vault, the approvals of your connections, the agent tokens and\n" +
			"the vault settings. Your services and connections stay as they are, and so do secrets in the system\n" +
			"keyring. Nothing is deleted but the machine key of a vault kept unlocked: the old vault moves, still\n" +
			"encrypted, to a folder named earlier-<time>-<id> in the vault directory, where its old passphrase opens\n" +
			"it should you find it again.\n\n" +
			"The command says all this first and asks whether to go on; the default is no. It then asks for the new\n" +
			"passphrase twice, ends a vault process that holds the old vault unlocked, moves the old vault and makes\n" +
			"an empty one. A run that was interrupted is finished by running the command again. Afterwards it names\n" +
			"the folder and the credentials that need their secret again: store each with 'qconnect credential set',\n" +
			"or import an encrypted export with 'qconnect config import'. A connection works again once 'qconnect\n" +
			"vault approve' approved it. The invocation log stays; 'qconnect vault logs verify' cannot confirm the\n" +
			"entries the old vault signed.\n\n" +
			"Only a person at a terminal can answer: without one, with --agent and where " + vault.AgentTokenEnv + "\n" +
			"is set, the command fails with admin-required, and no flag answers the question in advance.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			for _, name := range confirmingFlags {
				if c.Flags().Changed(name) {
					return &UsageError{&application.AdminRequiredError{
						Reason: "no flag starts over with an empty vault; a person answers the question at the terminal"}}
				}
			}
			return runVaultStartOver(c, opts)
		},
	}
	// Known only to be refused with admin-required rather than as an unknown flag, which an agent might work around.
	opts.program.AddGate(cmd, cobracli.Gates{Question: true, Change: true})
	for _, name := range confirmingFlags {
		_ = cmd.Flags().MarkHidden(name)
	}
	return cmd
}

var confirmingFlags = []string{"yes", "confirm"}

// startOverQuestion says what is lost before anything is asked for or changed.
const startOverQuestion = "Start over with an empty vault\n\n" +
	"You lose:  every password and key in the vault, the approvals of your connections,\n" +
	"           the agent tokens and the vault settings.\n" +
	"You keep:  your services and connections, and the old vault, still encrypted, in a\n" +
	"           folder of its own.\n\n" +
	"Do you have the recovery key? Then answer no and run 'qconnect vault passphrase\n" +
	"--recovery-key'. It sets a new passphrase, and you lose nothing.\n\n" +
	"start over with an empty vault? [y/N] "

func runVaultStartOver(c *cobra.Command, opts *Options) error {
	svc, err := startOverService(opts)
	if err != nil {
		return err
	}
	switch confirmed, err := readVaultConfirm(startOverQuestion); {
	case errors.Is(err, vault.ErrNoTerminal):
		return &UsageError{&application.AdminRequiredError{}}
	case err != nil:
		return err
	case !confirmed:
		fmt.Fprintln(c.OutOrStdout(), "nothing was changed")
		return nil
	}
	passphrase, err := askNewPassphrase("passphrase for the new vault: ")
	if errors.Is(err, vault.ErrNoTerminal) {
		return &UsageError{&application.AdminRequiredError{}}
	}
	if err != nil {
		return err
	}
	done, err := svc.StartOver(contextOrBackground(c.Context()), passphrase)
	if err != nil {
		return classifyUserError(err)
	}
	printStartedOver(c, done)
	return nil
}

// startOverService refuses everyone but a person at a terminal, and a vault there is nothing to start over with.
func startOverService(opts *Options) (*manage.Service, error) {
	if opts.Agent {
		return nil, &UsageError{&application.AdminRequiredError{}}
	}
	if err := requireAdminTerminal(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(os.Getenv(vault.AgentTokenEnv)) != "" {
		return nil, &UsageError{&application.AdminRequiredError{Reason: vault.AgentTokenEnv + " is set, so an agent may be " +
			"running this; a person unsets it and runs the command at a terminal"}}
	}
	v, err := vaultOf(opts)
	if err != nil {
		return nil, err
	}
	path, err := absConfigPath(opts)
	if err != nil {
		return nil, err
	}
	svc := vaultService(opts, config.NewStore(path), v)
	err = svc.CanStartOver()
	switch {
	case errors.Is(err, vault.ErrNoPassphrase):
		return nil, &UsageError{errors.New("the vault has no passphrase, so nothing is lost; run 'qconnect vault encrypt' to " +
			"set one, which keeps every secret")}
	case errors.Is(err, vault.ErrNothingToStartOver):
		return nil, &UsageError{err}
	case err != nil:
		return nil, classifyUserError(err)
	}
	return svc, nil
}

const plainCopiesWarning = "unencrypted copies of an earlier vault may still hold lost secrets; they are deleted the next time " +
	"you give the new passphrase, so take out what you need before: "

func printStartedOver(c *cobra.Command, done manage.StartedOver) {
	out := c.OutOrStdout()
	fmt.Fprintln(out, "the vault is empty now and has the new passphrase")
	for _, dir := range done.Folders {
		fmt.Fprintf(out, "%s keeps the old vault, still encrypted; its old passphrase opens it\n", dir)
	}
	if len(done.Credentials) > 0 {
		fmt.Fprintf(out, "%d %s a secret again: %s\n", len(done.Credentials),
			plural(len(done.Credentials), "credential needs", "credentials need"), strings.Join(done.Credentials, ", "))
		fmt.Fprintln(out, "store each with 'qconnect credential set <credential> <role>', or import an encrypted export with "+
			"'qconnect config import <file>'; then 'qconnect vault approve' lets the connections work again")
	}
	if vaultProcessSupported {
		fmt.Fprintln(out, "the new vault is locked now; 'qconnect vault unlock' opens it for later commands and agents")
	}
	if len(done.PlainCopies) > 0 {
		printNote(c, "qconnect: "+plainCopiesWarning+strings.Join(done.PlainCopies, ", "))
	}
	printNote(c, withQatlasPrefix(done.Warning))
	printNote(c, noRecoveryKeyNote)
}
