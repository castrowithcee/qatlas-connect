package vaultproc

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// OpenWithMachineKey opens the locked vault of the configuration at configPath with its machine key and hands
// it to a vault process (see StartProcess), where the vault's own sealed settings keep it unlocked. The vault
// is opened in a value of its own that it forgets again, so no caller's vault is unlocked by it and nothing
// it opens proves a person. Calls at once start one process: StartProcess starts none while one answers,
// and a second process for the same channel ends by itself. A lock that took the machine key away while the
// process started locks that process again. It reports whether a vault process holds the vault now; false
// with a nil error means there is no machine key to use.
func OpenWithMachineKey(ctx context.Context, configPath string, client *Client) (bool, error) {
	if !Supported {
		return false, nil
	}
	v := vault.New(filepath.Dir(configPath))
	opened, err := v.UnlockWithMachineKey()
	if !opened {
		return false, err
	}
	defer v.Forget()
	snap, err := v.Snapshot()
	if err != nil {
		return false, err
	}
	_, startErr := startProcess(ctx, configPath, snap, client)
	// A lock removes the machine key before it locks the process; one started after that lock is locked here,
	// also where the start failed late or the caller gave up.
	if !v.KeepsMachineKey() {
		lockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), DefaultRequestTimeout)
		defer cancel()
		lockErr := client.Lock(lockCtx)
		if startErr != nil && errors.Is(lockErr, ErrNotRunning) {
			lockErr = nil // the start failed before there was anything to lock
		}
		return false, errors.Join(startErr, lockErr)
	}
	return startErr == nil, startErr
}

// startProcess is StartProcess; a test replaces it to lock the vault while the process starts.
var startProcess = StartProcess

// OpeningWithMachineKey returns a copy of c that, where no vault process answers one of Connect's operations,
// opens the vault of the configuration at configPath with its machine key once (see OpenWithMachineKey) and
// asks again. Status and Lock never open the vault.
func (c *Client) OpeningWithMachineKey(configPath string) *Client {
	opening := *c
	opening.machineKeyConfig = configPath
	return &opening
}

// openedWithMachineKey opens the vault for a call no vault process answered, where c is OpeningWithMachineKey.
// A vault that does not open stays locked, and the call reports that no vault process runs.
func (c *Client) openedWithMachineKey(ctx context.Context) bool {
	if c.machineKeyConfig == "" {
		return false
	}
	opened, _ := OpenWithMachineKey(ctx, c.machineKeyConfig, c)
	return opened
}
