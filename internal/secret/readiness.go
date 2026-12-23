package secret

import (
	"context"
	"time"
)

// readinessTimeout bounds StoreReady. It is far shorter than storeTimeout, because the question asks nobody
// anything and only decides what a form offers. It is a variable only so a test can shorten it.
var readinessTimeout = 2 * time.Second

// readyStore is a Store that can say whether it would take a secret without being asked to hold one.
type readyStore interface {
	Ready(ctx context.Context) error
}

// StoreReady reports whether the system credential store can be used here: nil, or why it cannot, which
// StoreStateOf classifies. It never unlocks the store, shows no prompt, and answers within a short limit. A
// locked store counts as ready where an unlock prompt can reach a person.
func (r *Resolver) StoreReady(ctx context.Context) error {
	s, ok := r.store.(readyStore)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()
	return s.Ready(ctx)
}

func (systemStore) Ready(ctx context.Context) error {
	ready := storeReady // read here: a hanging check outlives this call, and a test replaces the variable
	_, err := within(ctx, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, ready(ctx)
	})
	return storeError(err)
}

func (s unavailableStore) Ready(context.Context) error { return s.err }

// Ready reports what Fail set.
func (s *MemoryStore) Ready(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unavailable
}
