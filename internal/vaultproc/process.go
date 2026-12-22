package vaultproc

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// SyncChange hands a change already written to the vault on to the vault process client of v, once one is
// reached: change runs against it, get, set, or delete, whatever the caller just did to the vault itself.
// It is the shared core the CLI's own syncVaultProcess and the TUI's equivalent both run, so 'qatlas
// credential set', 'qconnect credential delete', 'qconnect vault migrate', and the TUI's own role rows, guided
// setup, and migrate action all reach a running process the very same way.
//
// A change that went through is followed by the bindings of v, when it is unlocked in this process, so the
// process also knows the entries it was just handed secrets for.
//
// It reports nil wherever there is nothing to tell: v is nil, its vault has no vault process because it is
// not encrypted, or none is currently running to take the change at all. Any other failure is returned for
// the caller to turn into its own warning, together with secret.VaultProcessRemedy(err), since the vault
// itself already holds the change either way. The caller still checks first whether this platform runs a
// vault process at all (see Supported and the CLI's own vaultProcessSupported test seam), since
// that is a policy this package leaves entirely to its callers.
func SyncChange(ctx context.Context, v *vault.Vault, change func(context.Context, *Client) error) error {
	if v == nil {
		return nil
	}
	client, err := ProcessClientOf(v)
	if errors.Is(err, vault.ErrNotEncrypted) {
		return nil
	}
	if err == nil {
		err = change(ctx, client)
	}
	if err == nil {
		// A secret the process just took may belong to an entry it does not know yet, a forward credential
		// stored after it started among them. It checks every get against the entry ids and approvals of its
		// bindings, so it takes the ones of this process's vault, which the change is already part of. A vault
		// not unlocked in this process has none to hand on.
		if bindings, bindErr := v.Bindings(); bindErr == nil {
			err = client.Bind(ctx, bindings)
		}
	}
	if err == nil || errors.Is(err, ErrNotRunning) {
		return nil
	}
	return err
}

// LockProcess locks the vault process client of v, waiting a moment for its socket to close once it
// answers, so the very next read already finds the vault locked. It is the shared core the CLI's own
// lockVaultProcess and the TUI's equivalent both run ahead of a change after which a still-running process
// would serve what the vault no longer holds, or has no key to check any more: 'qconnect vault passphrase'
// and 'qconnect vault decrypt' retire the identity a process was unlocked with, and the TUI's own change
// passphrase and turn off encryption actions do the same. The change goes ahead either way.
//
// locked is true only once the process actually answered a lock; false with a nil err means there was
// nothing to lock at all (v nil, an unencrypted vault with no process, or none currently running). Any
// other err is for the caller to turn into its own warning, together with secret.EndVaultProcess(err).
func LockProcess(ctx context.Context, v *vault.Vault) (locked bool, err error) {
	if v == nil {
		return false, nil
	}
	client, err := ProcessClientOf(v)
	if err != nil {
		// An unencrypted vault has no vault process, and one whose recipient cannot be read has none this
		// program can reach either.
		return false, nil
	}
	return LockClient(ctx, client)
}

// LockClient is LockProcess for a client built earlier, for a vault that has no recipient any more.
func LockClient(ctx context.Context, client *Client) (locked bool, err error) {
	if err := client.Lock(ctx); err != nil {
		if errors.Is(err, ErrNotRunning) {
			return false, nil
		}
		return false, err
	}
	awaitProcessLocked(ctx, client)
	return true, nil
}

// EndReplaced ends the vault process that answered replaced (replaced is that error, from Status or any
// other call) for longer than a handover takes, one whose handover did not finish, and waits until it is
// gone. It returns the id of the process ended, 0 where it ended none. The caller has asked no secret of
// it; the next unlock asks for the passphrase again.
func EndReplaced(ctx context.Context, client *Client, replaced error) (pid int, err error) {
	pid, err = client.lock(ctx)
	if err != nil && !errors.Is(err, ErrNotRunning) {
		return 0, err
	}
	awaitProcessLocked(ctx, client)
	return pid, nil
}

// awaitProcessLocked waits briefly for a vault process that just answered a lock to close its socket, which
// it does right after answering. It mirrors the CLI's own awaitLocked (internal/cli/vault.go), kept here as
// its own small copy: both are a handful of lines around client.Status, not worth exporting either just for
// the other to share.
func awaitProcessLocked(ctx context.Context, client *Client) {
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if _, err := client.Status(ctx); errors.Is(err, ErrNotRunning) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ProcessClientOf returns the client of the vault process that would hold v unlocked, checked against v's
// own recipient: the same few lines 'qconnect vault status' and 'qconnect credential set' already build for
// themselves, exposed here so a caller outside internal/cli, such as the TUI's own migrate action, can
// reach one too without a copy of its own. It is nil-safe only in the sense that a v without a recipient, an
// unencrypted vault, reports vault.ErrNotEncrypted rather than a client that could never work.
func ProcessClientOf(v *vault.Vault) (*Client, error) {
	recipient, err := v.Recipient()
	if err != nil {
		return nil, err
	}
	return ClientFor(v.Dir(), recipient)
}

// EndEarlierKey locks the vault process that still holds the key v had before an unlock in this process
// moved v to a hybrid key, so the caller can start one with what v holds now. Such a process no longer proves
// v's key and cannot read what is sealed to it, so it is reached through the recipient of the earlier key.
// It returns the id of the process locked, 0 where none holds the earlier key alone: v did not move in this
// process, no process runs, or the one that runs proves v's key.
func EndEarlierKey(ctx context.Context, v *vault.Vault) (int, error) {
	earlier, ok := v.EarlierRecipient()
	if !ok {
		return 0, nil
	}
	current, err := ProcessClientOf(v)
	if err != nil {
		return 0, err
	}
	if _, err := current.Status(ctx); !errors.Is(err, ErrUnproven) {
		return 0, nil
	}
	old, err := ClientFor(v.Dir(), earlier)
	if err != nil {
		return 0, err
	}
	status, err := old.Status(ctx)
	if err != nil {
		// Whatever answers proves neither key; it is not this vault's process to lock here.
		return 0, nil
	}
	if err := old.Lock(ctx); err != nil && !errors.Is(err, ErrNotRunning) {
		return 0, err
	}
	awaitProcessLocked(ctx, current)
	return status.PID, nil
}
