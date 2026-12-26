package vaultproc

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/localipc"
)

// LockProcess locks the vault process client of v, waiting a moment for its socket to close once it
// answers, so the very next read already finds the vault locked. It is the shared core the CLI's own
// lockVaultProcess and the TUI's equivalent both run ahead of a change after which a still-running process
// would serve what the vault no longer holds, or has no key to check any more: 'qconnect vault passphrase'
// retires the identity a process was unlocked with, and the TUI's own change passphrase action does the same. The change goes ahead either way.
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

// End ends the vault process of the vault in vaultDir, for a caller that is about to move the vault's files. It
// fails unless no process serves the vault afterwards. recipient is the vault's; one that cannot be read, "" for
// instance, ends the process without asking it.
func End(ctx context.Context, vaultDir, recipient string) error {
	client, err := ClientFor(vaultDir, recipient)
	if err != nil {
		return err
	}
	if client.check() == nil {
		err = client.Lock(ctx)
	} else if _, err = client.Endpoint.EndHolder(ctx); errors.Is(err, localipc.ErrNotServed) {
		err = nil
	}
	var tooLong *PathTooLongError
	switch {
	case errors.Is(err, ErrNotRunning), errors.As(err, &tooLong): // no process serves a path that is too long
		return nil
	case err != nil:
		return translate(err)
	}
	return awaitGone(ctx, client.Endpoint)
}

// endTimeout bounds how long End waits for the process to let go of its channel; a test shortens it.
var endTimeout = 5 * time.Second

func awaitGone(ctx context.Context, endpoint localipc.Endpoint) error {
	var pid int
	var err error
	for deadline := time.Now().Add(endTimeout); time.Now().Before(deadline) && ctx.Err() == nil; {
		if pid, err = endpoint.Holder(ctx); errors.Is(err, localipc.ErrNotServed) {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err == nil {
		err = &PeerError{PID: pid, Err: errStillRuns}
	}
	return translate(err)
}

var errStillRuns = errors.New("the vault process was told to end and still runs")

// EndReplaced ends the vault process that answered ErrReplaced for longer than a handover takes, one whose
// handover did not finish, and waits until it is gone. It returns the id of the process ended, 0 where it
// ended none. The caller has asked no secret of it; the next unlock asks for the passphrase again.
func EndReplaced(ctx context.Context, client *Client) (pid int, err error) {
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
