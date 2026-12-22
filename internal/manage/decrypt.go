package manage

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// DecryptVault runs decrypt, which turns the vault's encryption off, with the vault process locked before it
// and, where it succeeds, once more after it. note is what LockVaultProcess says, "" when there was nothing
// to lock; err is that of decrypt.
func (s *Service) DecryptVault(ctx context.Context, why, next string, decrypt func() error) (note string, err error) {
	// Built before the change: a decrypted vault has no recipient to build a client from.
	var client *vaultproc.Client
	if v := s.vault(); s.processOK && v != nil {
		client, _ = vaultproc.ProcessClientOf(v)
	}
	note = s.LockVaultProcess(ctx, why, next)
	if err := decrypt(); err != nil {
		return note, err
	}
	// A call may have opened the vault with its machine key in between.
	if client != nil {
		locked, lockErr := vaultproc.LockClient(context.WithoutCancel(ctx), client)
		if again := s.lockNote("", next, locked, lockErr); again != "" {
			note = again
		}
	}
	return note, nil
}
