package secret

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestStoreReadyNamesEveryStateWithoutTouchingAnEntry(t *testing.T) {
	restoreReady, restoreTimeout := storeReady, readinessTimeout
	restoreGet, restoreSet := keyringGet, keyringSet
	t.Cleanup(func() {
		storeReady, readinessTimeout = restoreReady, restoreTimeout
		keyringGet, keyringSet = restoreGet, restoreSet
	})
	keyringGet = func(string, string) (string, error) { t.Error("an entry was read"); return "", nil }
	keyringSet = func(string, string, string) error { t.Error("an entry was written"); return nil }
	readinessTimeout = 20 * time.Millisecond
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	for name, tc := range map[string]struct {
		store Store
		ready func(context.Context) error
		want  error
	}{
		"ready":    {systemStore{}, func(context.Context) error { return nil }, nil},
		"locked":   {systemStore{}, func(context.Context) error { return fmt.Errorf("%w: %w", ErrUnavailable, ErrLocked) }, ErrLocked},
		"missing":  {systemStore{}, func(context.Context) error { return ErrUnavailable }, ErrUnavailable},
		"hanging":  {systemStore{}, func(context.Context) error { <-release; return nil }, ErrUnavailable},
		"disabled": {unavailableStore{err: ErrDisabled}, nil, ErrDisabled},
		"memory":   {NewMemoryStore(), nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			storeReady = tc.ready
			err := NewWith(nil, tc.store, nil, nil).StoreReady(context.Background())
			if !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
				t.Errorf("StoreReady() = %v, want %v", err, tc.want)
			}
		})
	}
}
