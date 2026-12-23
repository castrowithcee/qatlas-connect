//go:build linux || darwin || windows

package cli

import (
	"context"
	"errors"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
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
		TrustedKeys: keys, Clock: invokeLogClock})
	if errors.Is(err, vaultproc.ErrNotStarted) {
		return byHand
	}
	return err
}
