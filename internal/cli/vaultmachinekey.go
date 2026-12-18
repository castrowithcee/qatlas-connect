package cli

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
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

// keepUnlockedText is how the settings and the status name keeping the vault unlocked.
func keepUnlockedText(on bool) string {
	if on {
		return "on (the vault stays unlocked across restarts; idle timeout and max unlock do not apply)"
	}
	return "off"
}

// lockedAtText says when a vault process locks itself, or that it does not: a vault kept unlocked stays
// unlocked, so no time is named.
func lockedAtText(status vaultproc.Status) string {
	if status.KeepUnlocked {
		return "it is kept unlocked, so idle timeout and max unlock do not apply"
	}
	return "until " + formatLocksAt(status.LocksAt) + ", later when it is read before"
}

// lockField is the status field that says when the vault process locks itself; a vault kept unlocked has
// no such time, so it says that instead of a time far in the future.
func lockField(status vaultproc.Status) output.Field {
	if status.KeepUnlocked {
		return output.Field{Name: "keep_unlocked", Value: "the vault stays unlocked; idle timeout and max unlock do not apply"}
	}
	return output.Field{Name: "locks_at", Value: formatLocksAt(status.LocksAt)}
}

// The help of the vault commands for a vault set to stay unlocked.
const (
	keepStatusHelp = "\n\nA vault set to stay unlocked ('vault settings --keep-unlocked') is reported with the field " +
		"keep_unlocked in place of the time it locks itself: its idle timeout and maximum unlock time do not apply."
	keepUnlockHelp = "\n\nA vault set to stay unlocked ('vault settings --keep-unlocked') also opens by itself after a " +
		"restart, with a machine key, until it is locked; unlocking with the passphrase makes the key again after " +
		"a lock."
	keepLockHelp = "\n\nLocking also removes the machine key of a vault set to stay unlocked ('vault settings " +
		"--keep-unlocked'): it then stays locked until its passphrase is given, also after a restart."
)

// removeMachineKeyAfterLock takes the machine key of v away once its vault process locked itself, and locks
// again a vault process that a call opened with that key in between. It returns the warning to print, or "".
func removeMachineKeyAfterLock(ctx context.Context, v *vault.Vault, client *vaultproc.Client) string {
	note := removeMachineKey(v)
	ctx = contextOrBackground(ctx)
	if _, err := client.Status(ctx); err != nil {
		return note
	}
	if err := client.Lock(ctx); err != nil {
		return joinNotes(note, "qconnect: warning: the vault was opened again with its machine key while it "+
			"was locked and could not be locked once more: "+err.Error())
	}
	awaitLocked(ctx, client)
	return note
}
