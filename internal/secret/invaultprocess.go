package secret

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// processVault is a vault process as the cascade asks it: a client of one, or for a tool call that runs in the
// vault process itself the part of it that serves the call.
type processVault interface {
	Get(ctx context.Context, credential, role string, scope vault.Scope) (string, bool, error)
	StoreRefreshToken(ctx context.Context, credential string, scope vault.Scope, old, rotated string) (string, error)
}

// ForCall returns the resolver of one tool call that runs in the vault process of the vault below dir. It reads
// neither the environment nor the system credential store, holds no key, and delivers through held the values
// of the first connection it is bound to alone.
func ForCall(dir string, held *vaultproc.CallSecrets, red *redact.Redactor) *Resolver {
	r := NewWith(nil, nil, NewFile(filepath.Join(dir, FileName)), red).WithVault(vault.New(dir), nil)
	r.held = held
	return r
}

// processVault returns what answers for the vault while it is locked in this process, or nil for nothing.
func (r *Resolver) processVault() processVault {
	if r.held != nil {
		return r.held
	}
	if client := r.processClient(); client != nil {
		return client
	}
	return nil
}

// RunsInVaultProcess reports whether a tool call of the connection resolved describes runs in the vault process
// instead of this one: its credential is of type vault, and a vault process can hold that vault.
func (r *Resolver) RunsInVaultProcess(resolved *config.Resolved) bool {
	return r != nil && resolved.Secrets.Type == config.CredentialTypeVault && !r.needsCaller(resolved) &&
		r.processClient() != nil
}

// needsCaller reports whether a call needs a value only the calling process has: a role of its credential that
// an environment variable sets, or a forward credential, which may lie in the system credential store.
//
// shortcut: such a call stays here as a whole, until the caller hands these values over with it.
func (r *Resolver) needsCaller(resolved *config.Resolved) bool {
	if len(resolved.ForwardSecrets) > 0 {
		return true
	}
	for _, role := range resolved.SecretRoles {
		if r.env(EnvName(resolved.Credential, resolved.Secrets, role)) != "" {
			return true
		}
	}
	return false
}

// InvokeInVaultProcess runs request, a tool call of the connection resolved describes, in the vault process and
// returns its outcome. A vault process that cannot be reached is told like one that cannot deliver the secret.
// An error that matches vaultproc.ErrOutcomeUnknown means that the call may have run.
func (r *Resolver) InvokeInVaultProcess(ctx context.Context, resolved *config.Resolved, request []byte) ([]byte, error) {
	role := ""
	if len(resolved.SecretRoles) > 0 {
		role = resolved.SecretRoles[0]
	}
	client := r.processClient()
	if client == nil {
		return nil, &VaultLockedError{Credential: resolved.Credential, Role: role}
	}
	outcome, err := client.Invoke(ctx, request)
	switch {
	case err == nil:
		return outcome, nil
	case errors.Is(err, vaultproc.ErrOutcomeUnknown), errors.Is(err, vaultproc.ErrBusy):
		return nil, err
	case errors.Is(err, vaultproc.ErrNotRunning):
		return nil, &VaultLockedError{Credential: resolved.Credential, Role: role}
	}
	return nil, &VaultProcessError{Credential: resolved.Credential, Role: role, Err: err}
}
