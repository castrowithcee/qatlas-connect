package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// removeMachineKey takes the machine key of v away, as every lock does, so the vault stays locked until the
// passphrase is given again, also across a restart. It returns the warning to print when that failed.
func removeMachineKey(v *vault.Vault) string {
	if err := v.RemoveMachineKey(); err != nil {
		return "qconnect: warning: the machine key could not be removed, so the vault may open again without " +
			"the passphrase: " + err.Error()
	}
	return ""
}

// joinNotes joins the notes that are not empty, one per line.
func joinNotes(notes ...string) string {
	var joined string
	for _, note := range notes {
		if note != "" && joined != "" {
			joined += "\n"
		}
		joined += note
	}
	return joined
}

// errKeepUnlockedDeclined is the answer no to keeping the vault unlocked; nothing was written.
var errKeepUnlockedDeclined = errors.New("the vault is not kept unlocked; nothing was changed")

// keepUnlockedWarning is what keeping the vault unlocked exposes it to.
const keepUnlockedWarning = "warning: a vault kept unlocked opens after a restart with a machine key stored on " +
	"this device: every program of this user can open the vault with it, and so can anyone who copies the " +
	"whole disk or takes a device without disk encryption"

// confirmKeepUnlocked shows the warning and asks whether to keep the vault unlocked; anything but yes is no.
func confirmKeepUnlocked(c *cobra.Command) bool {
	printNote(c, keepUnlockedWarning)
	ok, err := readVaultConfirm("keep the vault unlocked? [y/N] ")
	return err == nil && ok
}
