package manage

import (
	"context"
	"path/filepath"

	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// OpenWithMachineKey opens the locked vault of the service's configuration with its machine key and hands it
// to a vault process, where client finds none and the vault's own settings keep it unlocked (see
// vaultproc.OpenWithMachineKey). It reports whether it did; a nil service opens nothing.
func (s *Service) OpenWithMachineKey(ctx context.Context, client *vaultproc.Client) bool {
	if s == nil {
		return false
	}
	path, err := filepath.Abs(s.Path())
	if err != nil {
		return false
	}
	opened, _ := vaultproc.OpenWithMachineKey(ctx, path, client)
	return opened
}
