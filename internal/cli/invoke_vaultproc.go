package cli

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var errForeignConfig = errors.New("the configuration does not belong to the vault this vault process holds")

// loadForCall reads the configuration a call names, for a caller whose home directory is home (see config.LoadFor).
type loadForCall func(path, home string) (*capability.Registry, *config.Config, error)

// executeInvokes runs tool calls in the vault process, each with a core, a redactor and a resolver of its own.
// clock is the one of Options.
func executeInvokes(load loadForCall, clock func() time.Time) vaultproc.Execute {
	return func(ctx context.Context, call *vaultproc.Call) vaultproc.Executed {
		redactor := &redact.Redactor{}
		if call.Test {
			return testInVault(ctx, call, redactor, load)
		}
		open := func(path, home, operation string, wait *capability.WaitOptions) (*application.Core, error) {
			if !filepath.IsAbs(path) || !call.Serves(invokeLogDir(path)) {
				return nil, errForeignConfig
			}
			registry, cfg, err := load(path, home)
			if err != nil {
				return nil, err
			}
			if wait != nil {
				if err := checkWait(registry, operation, *wait); err != nil {
					return nil, err
				}
			}
			core := application.New(registry, cfg, secret.ForCall(filepath.Dir(path), call.Secrets, redactor), redactor)
			core.SetClock(clock)
			// Early enough that the outcome and the log entry are done before the caller, or a lock, gives up.
			core.SetAbandonGrace(interruptGrace * 2 / 5)
			return core, nil
		}
		return application.ServeInvoke(ctx, call, redactor, open)
	}
}
