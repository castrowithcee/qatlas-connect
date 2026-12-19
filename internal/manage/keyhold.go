package manage

import (
	"context"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// keyHoldAskTimeout bounds one ask of the vault process.
const keyHoldAskTimeout = 2 * time.Second

// KeyHold keeps a surface's own hold on the key of a vault it unlocks itself and applies the rules of
// WindowKey to it, for a surface whose requests and checks run at the same time.
type KeyHold struct {
	vault *vault.Vault
	now   func() time.Time
	ask   func(context.Context) (vaultproc.Status, error)

	mu      sync.Mutex
	since   time.Time
	seenPID int
	busy    int
}

// NewKeyHold returns the hold on the key of v, which may be nil for no vault. A nil ask asks the vault
// process of v.
func NewKeyHold(v *vault.Vault, now func() time.Time, ask func(context.Context) (vaultproc.Status, error)) *KeyHold {
	if ask == nil && vaultproc.Supported {
		ask = func(ctx context.Context) (vaultproc.Status, error) {
			client, err := vaultproc.ProcessClientOf(v)
			if err != nil {
				return vaultproc.Status{}, err
			}
			return client.Status(ctx)
		}
	}
	return &KeyHold{vault: v, now: now, ask: ask}
}

// Begin marks an unlock or hand-off in flight until the returned func is called: the key is neither
// forgotten nor matched to a vault process meanwhile.
func (h *KeyHold) Begin() (end func()) {
	h.mu.Lock()
	h.busy++
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		h.busy--
		h.mu.Unlock()
	}
}

// Unlocked starts the hold on a key the surface just unlocked, with no vault process seen yet.
func (h *KeyHold) Unlocked() {
	h.mu.Lock()
	h.since, h.seenPID = h.now(), 0
	h.mu.Unlock()
}

// Enforce forgets the key when the vault was locked elsewhere or its maximum unlock duration is over, and
// then calls forgotten before any new unlock can begin.
func (h *KeyHold) Enforce(ctx context.Context, forgotten func()) {
	if h.vault == nil {
		return
	}
	h.mu.Lock()
	key := h.keyLocked()
	h.mu.Unlock()
	if !key.Held {
		return
	}
	forget := key.Expired(MaxUnlock(h.vault), h.now())
	if !forget && h.ask != nil {
		ask, cancel := context.WithTimeout(ctx, keyHoldAskTimeout)
		status, err := h.ask(ask)
		cancel()
		if forget = LockedElsewhere(key, status, err); !forget {
			key = key.Seen(status, err)
		}
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.busy > 0 || !h.since.Equal(key.Since) {
		return // unlocked anew while asking
	}
	if !forget {
		h.seenPID = key.SeenPID
		return
	}
	h.vault.Forget()
	h.since, h.seenPID = time.Time{}, 0
	forgotten()
}

// keyLocked is the hold as the rules read it, kept in step with the vault itself. Callers must hold h.mu.
func (h *KeyHold) keyLocked() WindowKey {
	state, err := h.vault.State()
	// A state that cannot be read changes nothing.
	held := state == vault.StateUnlocked || err != nil && !h.since.IsZero()
	switch {
	case held && h.since.IsZero():
		h.since = h.now()
	case !held:
		h.since, h.seenPID = time.Time{}, 0
	}
	return WindowKey{Held: held, Since: h.since, SeenPID: h.seenPID, Busy: h.busy > 0}
}
