package cli

import (
	"context"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// testInVault runs, in the vault process, the connection test a window handed over.
func testInVault(ctx context.Context, call *vaultproc.Call, redactor *redact.Redactor,
	load func(path string) (*capability.Registry, *config.Config, error)) vaultproc.Executed {
	return application.ServeTest(ctx, call, redactor,
		func(path, connection string) (*capability.Registry, *config.Resolved, *secret.Resolver, error) {
			if !filepath.IsAbs(path) || !call.Serves(invokeLogDir(path)) {
				return nil, nil, nil, errForeignConfig
			}
			registry, cfg, err := load(path)
			if err != nil {
				return nil, nil, nil, err
			}
			resolved, err := cfg.Resolve(connection, "")
			if err != nil {
				return nil, nil, nil, err
			}
			cfg.ApplyRunningTools(resolved, time.Now())
			return registry, resolved, secret.ForCall(filepath.Dir(path), call.Secrets, redactor), nil
		})
}
