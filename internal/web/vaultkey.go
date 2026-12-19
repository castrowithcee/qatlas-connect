package web

import (
	"context"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// vaultCheckInterval is the period of the background check of the vault key. A var so a test can shorten it.
var vaultCheckInterval = 5 * time.Second

// vaultAskTimeout bounds one ask of the vault process.
const vaultAskTimeout = 2 * time.Second

// vaultStatusFn asks the vault process of v for its status. A test replaces it, since every in-process
// server reports the id of the test binary.
var vaultStatusFn = func(ctx context.Context, v *vault.Vault) (vaultproc.Status, error) {
	client, err := vaultproc.ProcessClientOf(v)
	if err != nil {
		return vaultproc.Status{}, err
	}
	return client.Status(ctx)
}

// keyState is what this run remembers of its own hold on the vault key, the input of manage.WindowKey.
// Guarded by Server.mu.
type keyState struct {
	since   time.Time
	seenPID int
	busy    int
}

// windowKeyLocked is this run's hold on the key as the management rules read it, with the remembered unlock
// time kept in step with the vault itself. Callers must hold s.mu.
func (s *Server) windowKeyLocked() manage.WindowKey {
	held := false
	if s.vault != nil {
		state, err := s.vault.State()
		// A state that cannot be read changes nothing.
		held = state == vault.StateUnlocked || err != nil && !s.key.since.IsZero()
	}
	switch {
	case held && s.key.since.IsZero():
		s.key.since = s.now()
	case !held:
		s.key.since, s.key.seenPID = time.Time{}, 0
	}
	return manage.WindowKey{Held: held, Since: s.key.since, SeenPID: s.key.seenPID, Busy: s.key.busy > 0}
}

// beginKeyWork marks an unlock or hand-off in flight until the returned func is called: the key is neither
// forgotten nor matched to a vault process meanwhile.
func (s *Server) beginKeyWork() (end func()) {
	s.mu.Lock()
	s.key.busy++
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.key.busy--
		s.mu.Unlock()
	}
}

// restartKeyClock starts the hold on a key this run just unlocked, with no vault process seen yet.
func (s *Server) restartKeyClock() {
	s.mu.Lock()
	s.key.since, s.key.seenPID = s.now(), 0
	s.mu.Unlock()
}

// enforceVaultRule applies the vault rule unless a write is in flight, which keeps its key until done.
func (s *Server) enforceVaultRule(ctx context.Context) {
	if s.vault == nil {
		return
	}
	s.checkMu.Lock()
	defer s.checkMu.Unlock()
	if !s.writeMu.TryLock() {
		return
	}
	defer s.writeMu.Unlock()
	s.applyVaultRule(ctx)
}

// applyVaultRule applies the management rules for a key this run holds itself: when the vault was locked
// elsewhere or its maximum unlock duration is over, it forgets the key and ends the admin approval. It
// renews no approval, so a check is never activity. Callers must hold s.writeMu.
func (s *Server) applyVaultRule(ctx context.Context) {
	if s.vault == nil {
		return
	}
	s.mu.Lock()
	key := s.windowKeyLocked()
	now := s.now()
	s.mu.Unlock()
	if !key.Held {
		return
	}
	forget := key.Expired(manage.MaxUnlock(s.vault), now)
	if !forget && vaultproc.Supported {
		ask, cancel := context.WithTimeout(ctx, vaultAskTimeout)
		status, err := vaultStatusFn(ask, s.vault)
		cancel()
		forget = manage.LockedElsewhere(key, status, err)
		if !forget {
			key = key.Seen(status, err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.key.busy > 0 || !s.key.since.Equal(key.Since) {
		return // unlocked anew while asking
	}
	if forget {
		s.vault.Forget()
		s.key = keyState{}
		s.admin.End()
		return
	}
	s.key.seenPID = key.SeenPID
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
