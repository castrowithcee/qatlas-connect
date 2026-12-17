package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// unlockProcess is what 'vault unlock' found of the vault process before it asked for the passphrase.
type unlockProcess struct {
	client     *vaultproc.Client
	configPath string
	// done is true when a process already holds the vault and nothing is asked.
	done bool
	// running is true when a process held the vault with the X25519 key the unlock moves; status is its own.
	running bool
	status  vaultproc.Status
}

// vaultProcessBeforeUnlock looks at the vault process of v before 'vault unlock' asks for the passphrase. A
// process that holds the vault already leaves nothing to ask, unless the vault still has the X25519 key every
// unlock moves to a post-quantum key: that process is replaced once the unlock moved it (see
// endEarlierKeyProcess), as is one that cannot prove the vault's key because it still holds the key from
// before the move. A process whose program was replaced and one of the release before qatlas-connect are
// ended first.
func vaultProcessBeforeUnlock(c *cobra.Command, opts *Options, v *vault.Vault) (unlockProcess, error) {
	ctx := contextOrBackground(c.Context())
	client, err := vaultProcessClient(v)
	if err != nil {
		return unlockProcess{}, classifyUserError(err)
	}
	before := unlockProcess{client: client}
	status, err := client.Status(ctx)
	switch {
	case err == nil:
		if st, stErr := v.Status(); stErr != nil || !st.KeyStale {
			printAlreadyUnlocked(c, status)
			before.done = true
			return before, nil
		}
		before.running, before.status = true, status
	case errors.Is(err, vaultproc.ErrReplaced):
		// Its program was replaced and no successor took over, so it cannot be asked to lock; ending it is
		// what 'vault lock' does.
		pid, endErr := vaultproc.EndReplaced(ctx, client, err)
		if endErr != nil {
			return before, endErr
		}
		if pid > 0 {
			fmt.Fprintf(c.ErrOrStderr(), "qconnect: ended the vault process (pid %d), whose program was "+
				"replaced since it started\n", pid)
		}
	case !errors.Is(err, vaultproc.ErrNotRunning) && !errors.Is(err, vaultproc.ErrUnproven):
		return before, err
	}
	// This release cannot ask a vault process of the earlier one; ended, it no longer holds the vault beside
	// the process started here.
	ended, err := manage.EndEarlier(ctx, opts.Config, v)
	for _, pid := range ended {
		fmt.Fprintf(c.ErrOrStderr(), "qconnect: ended the vault process of the release before qatlas-connect "+
			"(pid %d), which held the vault unlocked\n", pid)
	}
	if err != nil {
		return before, err
	}
	before.configPath, err = absConfigPath(opts)
	return before, err
}

// endEarlierKeyProcess locks, right after the unlock, the vault process that still holds the key from before
// the vault moved to a post-quantum key, so the one started next holds the new key. done is true where the
// process that held the vault before the unlock still holds it, because the unlock did not move the vault,
// as on a file system without hard links: nothing is started then.
func endEarlierKeyProcess(c *cobra.Command, v *vault.Vault, before unlockProcess) (bool, error) {
	pid, err := vaultproc.EndEarlierKey(contextOrBackground(c.Context()), v)
	switch {
	case err != nil:
		return false, err
	case pid > 0:
		fmt.Fprintf(c.ErrOrStderr(), "qconnect: locked the vault process (pid %d), which held the vault's key "+
			"from before it moved to a post-quantum key\n", pid)
	case before.running:
		printAlreadyUnlocked(c, before.status)
		return true, nil
	}
	return false, nil
}

func printAlreadyUnlocked(c *cobra.Command, status vaultproc.Status) {
	fmt.Fprintf(c.OutOrStdout(), "the vault is already unlocked in a vault process (pid %d) until %s, "+
		"later when it is read before; 'qconnect vault lock' locks it at once\n",
		status.PID, formatLocksAt(status.LocksAt))
}

// followKeyMove replaces, after requireAdmin unlocked v, the vault process that still holds the key from
// before the unlock moved v to a post-quantum key (see manage.ReplaceEarlierKeyProcess), and tells on stderr
// what it did. The management command goes ahead either way.
func followKeyMove(opts *Options, v *vault.Vault) {
	path, err := absConfigPath(opts)
	if err != nil || opts.errOut == nil {
		return
	}
	notice := manage.KeyMoveNotice(manage.ReplaceEarlierKeyProcess(context.Background(), path, v))
	if notice != "" {
		fmt.Fprintf(opts.errOut, "qconnect: %s\n", opts.Redactor.Apply(notice))
	}
}
