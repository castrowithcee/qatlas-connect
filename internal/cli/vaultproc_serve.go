//go:build linux || darwin || windows

package cli

import (
	"context"
	"errors"
	"path/filepath"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// vaultProcessPlatform reports whether this platform runs a vault process.
const vaultProcessPlatform = true

// runVaultServe is 'qconnect vault serve', the vault process itself (see vaultproc.Serve). It is started by
// 'qconnect vault unlock', or by the TUI's own 'ctrl+l' (see vaultproc.StartProcess); run any other way, it
// refuses before it reads anything. As a successor it is started by a running vault process from the program
// an update installed; only a platform that hands the vault over starts one (see vaultHandoverPlatform).
func runVaultServe(opts *Options, _ *capability.Registry, successor bool) error {
	byHand := &UsageError{errors.New("'qconnect vault serve' is started by 'qconnect vault unlock'; run that instead")}
	if !vaultServePrepared {
		return byHand
	}
	path, err := absConfigPath(opts)
	if err != nil {
		return err
	}
	var keys []ssh.PublicKey
	if vaultHandoverPlatform {
		keys = releaseKeys()
	}
	err = vaultproc.Serve(context.Background(), vaultproc.ServeOptions{ConfigPath: path, Successor: successor,
		SuccessorConfig: successorConfigPath, TrustedKeys: keys, Clock: invokeLogClock})
	if errors.Is(err, vaultproc.ErrNotStarted) {
		return byHand
	}
	return err
}

// successorConfigPath is the configuration file a successor serves, started with path. A vault process of
// the release before qatlas-connect that serves the default location of that release starts its successor
// with that location's file, which this release reaches only once migrated. Where path is exactly that file,
// nothing in the environment the successor was started with names an explicit place, and such a process
// serves the vault, the successor migrates as a run from the default location does and serves the current
// default file. It does not start when the migration fails or the migrated vault is not the one key opens,
// rather than serve a place no new client reaches: its recipient is key's own or, while a move to a hybrid
// key has not written the new one yet, that of key's previous key. Any other path stays as it is.
func successorConfigPath(path string, key *kitvault.Key) (string, error) {
	vaultDir := vault.New(filepath.Dir(path)).Dir()
	if vaultServePlaceNamed || !config.LegacyDefault(path) || !vaultproc.EarlierServes(vaultDir) {
		return path, nil
	}
	current, err := config.MigrateDefault()
	if err != nil {
		return "", err
	}
	recipient, err := vault.New(filepath.Dir(current)).Recipient()
	if err != nil || !opensRecipient(key, recipient) {
		return "", errors.New("the vault in the current configuration directory is not the vault handed over")
	}
	return current, nil
}

// opensRecipient reports whether recipient is that of key or of its previous key.
func opensRecipient(key *kitvault.Key, recipient string) bool {
	previous := key.Previous()
	return recipient == key.Recipient().String() || previous != nil && recipient == previous.Recipient().String()
}
