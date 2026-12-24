package manage

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// EndEarlierProcesses is EndEarlier for the surfaces that work through s.
func (s *Service) EndEarlierProcesses(ctx context.Context, v *vault.Vault) ([]int, error) {
	return EndEarlier(ctx, v)
}

// EndEarlier ends the vault process of the release before qatlas-connect that holds v unlocked (see
// vaultproc.EndEarlier) and returns the id of the process it ended, none where there was none.
func EndEarlier(ctx context.Context, v *vault.Vault) ([]int, error) {
	pid, err := vaultproc.EndEarlier(ctx, v.Dir())
	if err != nil || pid == 0 {
		return nil, err
	}
	return []int{pid}, nil
}
