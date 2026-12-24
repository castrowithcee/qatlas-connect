package cli

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// invokeInVaultProcess is whether the vault process runs the tool calls whose credential it holds, so the secret
// never leaves it. It is off in every build that ships; only a test switches it on, and nothing a user or an
// agent sets reaches it.
var invokeInVaultProcess = false

var errForeignConfig = errors.New("the configuration does not belong to the vault this vault process holds")

// executeInvokes runs tool calls in the vault process, each with a core, a redactor and a resolver of its own.
// load reads the configuration a call names.
func executeInvokes(load func(path string) (*capability.Registry, *config.Config, error)) vaultproc.Execute {
	return func(ctx context.Context, call *vaultproc.Call) vaultproc.Executed {
		redactor := &redact.Redactor{}
		if call.Test {
			return testInVault(ctx, call, redactor, load)
		}
		open := func(path, operation string, wait *capability.WaitOptions) (*application.Core, error) {
			if !filepath.IsAbs(path) || !call.Serves(invokeLogDir(path)) {
				return nil, errForeignConfig
			}
			registry, cfg, err := load(path)
			if err != nil {
				return nil, err
			}
			if wait != nil {
				if err := checkWait(registry, operation, *wait); err != nil {
					return nil, err
				}
			}
			core := application.New(registry, cfg, secret.ForCall(filepath.Dir(path), call.Secrets, redactor), redactor)
			// Early enough that the outcome and the log entry are done before the caller, or a lock, gives up.
			core.SetAbandonGrace(interruptGrace * 2 / 5)
			return core, nil
		}
		return application.ServeInvoke(ctx, call, redactor, open)
	}
}
