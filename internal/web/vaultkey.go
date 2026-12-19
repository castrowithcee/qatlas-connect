package web

import (
	"context"
	"time"
)

// vaultCheckInterval is the period of the background check of the vault key. A var so a test can shorten it.
var vaultCheckInterval = 5 * time.Second

// enforceVaultRule applies the vault rule unless a write is in flight, which keeps its key until done.
func (s *Server) enforceVaultRule(ctx context.Context) {
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	if !s.writeMu.TryLock() {
		return
	}
	defer s.writeMu.Unlock()
	s.applyVaultRule(ctx)
}

// applyVaultRule ends the admin approval together with the vault key this run holds itself, by the rules of
// the management core. It renews no approval, so a check is never activity. Callers must hold s.writeMu.
func (s *Server) applyVaultRule(ctx context.Context) {
	s.key.Enforce(ctx, func() {
		s.mu.Lock()
		s.admin.End()
		s.mu.Unlock()
	})
}

// watchVault checks the key every vaultCheckInterval until ctx ends.
func (s *Server) watchVault(ctx context.Context) {
	t := time.NewTicker(vaultCheckInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.enforceVaultRule(ctx)
		}
	}
}
