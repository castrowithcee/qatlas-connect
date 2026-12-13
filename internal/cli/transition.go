package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
)

// newTransitionCommand is the transition step of a self-update: the kit runs the program it just installed
// with these arguments and the previously installed version as the last one, right after every installation,
// a rollback included, so that a new version migrates what it needs itself. There is nothing to migrate yet,
// so it reads and writes nothing (no configuration, vault, vault process, network, or output), ignores the
// version, and succeeds at once: the vault handover waits only vaultproc.HandoverTimeout for it.
//
// The arguments are a lasting contract: every older installation calls the new program with them. Change or
// remove this command only after direct updates from versions that call it this way are excluded through the
// kit's direct minimum version (release.DirectUpdateAsset).
func newTransitionCommand() *cobra.Command {
	return &cobra.Command{
		Use:    selfupdate.TransitionCommand + " [previous-version]",
		Short:  "Transition step run by the self-update after an installation",
		Hidden: true,
		Args:   cobra.MaximumNArgs(1),
		RunE:   func(*cobra.Command, []string) error { return nil },
	}
}
