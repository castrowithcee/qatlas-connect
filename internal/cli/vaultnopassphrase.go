package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/output"
)

// noPassphraseText is the state 'vault status' names a vault without a passphrase by. JSON and the other
// machine formats keep the identifier unencrypted.
const noPassphraseText = "no passphrase"

// statusFor is the status as format shows it: a person reads the state of a vault without a passphrase in words.
func statusFor(format output.Format, status output.Object) output.Object {
	if format != output.FormatTable {
		return status
	}
	for i, f := range status.Fields {
		if f.Name == "state" && f.Value == string(vault.StateUnencrypted) {
			status.Fields[i].Value = noPassphraseText
		}
	}
	return status
}

// openVaultStep is nextStep for vault-locked: unlocking the vault, or setting the passphrase it lacks, which
// unlocking would not do.
func openVaultStep(err error, r route) string {
	if errors.Is(err, vault.ErrNoPassphrase) {
		if r == routeMCP || r == routeAgent {
			return "agents cannot set the passphrase of the vault; ask the user to run 'qconnect vault encrypt' in a " +
				"terminal or to set it in 'qconnect tui', then try again"
		}
		return "run 'qconnect vault encrypt' in a terminal, or open 'qconnect tui', and set the passphrase of the " +
			"vault, then try again"
	}
	// Where a vault process runs, 'vault unlock' keeps the vault open for every later call, the
	// broker's included; elsewhere it only opens it for itself.
	switch {
	case vaultProcessPlatform && r == routeMCP:
		return "agents cannot unlock the vault; ask the user to run 'qconnect vault unlock' in a terminal, " +
			"which keeps it unlocked for later calls (a vault set to stay unlocked needs it after a lock too), then try again"
	case vaultProcessPlatform:
		return "run 'qconnect vault unlock' in a terminal, which keeps it unlocked for later commands " +
			"(a vault set to stay unlocked needs it after a lock too), then try again"
	case r == routeMCP:
		return "agents cannot unlock the vault; ask the user to unlock it"
	}
	return "run 'qconnect vault unlock' in a terminal, or press ctrl+l in 'qconnect tui'"
}

// earlierVaultsText names each directory that keeps an earlier encrypted vault, "" for none.
func earlierVaultsText(v *vault.Vault) string {
	var b strings.Builder
	for _, dir := range v.EarlierVaults() {
		fmt.Fprintf(&b, "%s keeps the earlier encrypted vault that lay beside it; its earlier passphrase still opens it\n", dir)
	}
	return b.String()
}
