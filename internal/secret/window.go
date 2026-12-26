package secret

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// RequireApproval refuses, in the vault process, the connection resolved describes unless the vault approved it as
// it is now. Elsewhere it refuses nothing.
func (r *Resolver) RequireApproval(ctx context.Context, resolved *config.Resolved) error {
	return r.allowFromCaller(r.ForConnection(ctx, resolved), resolved.Credential, "")
}

// TestInVaultProcess runs the connection test request describes, of the connection resolved describes, in the
// vault process (see vaultproc.Client.TestConnection).
func (r *Resolver) TestInVaultProcess(ctx context.Context, resolved *config.Resolved, request []byte) ([]byte, error) {
	client := r.processClient()
	if client == nil {
		return nil, &notHeldError{LockedFor(resolved)}
	}
	answer, err := client.TestConnection(ctx, request)
	switch {
	case err == nil, ctx.Err() != nil, errors.Is(err, vaultproc.ErrBusy), errors.Is(err, vaultproc.ErrUpdatedBeforeCall):
		return answer, err
	case errors.Is(err, vaultproc.ErrLockedBeforeCall):
		return nil, LockedFor(resolved)
	case errors.Is(err, vaultproc.ErrNotRunning):
		return nil, &notHeldError{LockedFor(resolved)}
	}
	locked := LockedFor(resolved)
	return nil, &VaultProcessError{Credential: locked.Credential, Role: locked.Role, Err: err}
}
