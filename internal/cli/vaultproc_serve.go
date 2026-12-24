//go:build linux || darwin || windows

package cli

import (
	"context"
	"errors"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// vaultProcessPlatform reports whether this platform runs a vault process.
const vaultProcessPlatform = true

// runVaultServe is 'qconnect vault serve', the vault process itself (see vaultproc.Serve). It is started by
// 'qconnect vault unlock', or by the TUI's own 'ctrl+l' (see vaultproc.StartProcess); run any other way, it
// refuses before it reads anything. As a successor it is started by a running vault process from the program
// an update installed; only a platform that hands the vault over starts one (see vaultHandoverPlatform).
func runVaultServe(opts *Options, registry *capability.Registry, successor bool) error {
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
	serve := vaultproc.ServeOptions{ConfigPath: path, Successor: successor, TrustedKeys: keys, Version: version,
		Clock: invokeLogClock}
	if invokeInVaultProcess {
		serve.Execute = executeInvokes(func(path string) (*capability.Registry, *config.Config, error) {
			cfg, err := config.Load(path, registry)
			return registry, cfg, err
		})
	}
	err = vaultproc.Serve(context.Background(), serve)
	if errors.Is(err, vaultproc.ErrNotStarted) {
		return byHand
	}
	return err
}
