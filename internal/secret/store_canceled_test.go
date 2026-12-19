package secret

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// answerFromKeyring replaces the platform calls: get answers every read, and the store is always ready.
func answerFromKeyring(t *testing.T, get func(service, key string) (string, error)) {
	t.Helper()
	previousReady, previousGet := storeReady, keyringGet
	storeReady, keyringGet = func(context.Context) error { return nil }, get
	t.Cleanup(func() { storeReady, keyringGet = previousReady, previousGet })
}

// A call that ends while the keyring is being read fails alone: the next call asks the keyring again.
func TestEndedCallDoesNotBlockTheStore(t *testing.T) {
	for name, end := range map[string]func(context.Context) (context.Context, context.CancelFunc){
		"canceled": context.WithCancel,
		"deadline": func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, 10*time.Millisecond)
		},
	} {
		t.Run(name, func(t *testing.T) {
			reading, release := make(chan struct{}, 1), make(chan struct{})
			answerFromKeyring(t, func(string, string) (string, error) {
				reading <- struct{}{}
				<-release
				return "stored-value", nil
			})
			r := NewWith(nil, systemStore{}, nil, nil)

			ctx, cancel := end(context.Background())
			defer cancel()
			if name == "canceled" {
				go func() {
					<-reading
					cancel()
				}()
			}
			if _, err := r.Resolve(ctx, credName, keyringCred(), role); err == nil {
				t.Fatal("Resolve() delivered although its call had ended")
			}

			close(release)
			if name == "deadline" {
				<-reading
			}
			got, err := r.Resolve(context.Background(), credName, keyringCred(), role)
			if err != nil || got.Secret != "stored-value" {
				t.Errorf("Resolve() after an ended call = %v, want the stored value", err)
			}
		})
	}
}

// A keyring that does not answer within its own limit is still remembered, so the next role does not wait.
func TestSilentStoreIsRemembered(t *testing.T) {
	shortenStoreTimeout(t, 10*time.Millisecond)
	release := make(chan struct{})
	defer close(release)
	r := NewWith(nil, blockingStore{release: release}, nil, nil)

	if _, state := r.fromStore(context.Background(), "key"); state != StoreTimedOut {
		t.Fatalf("state = %q, want %q", state, StoreTimedOut)
	}
	r.store = &countingStore{err: keyring.ErrNotFound}
	if _, state := r.fromStore(context.Background(), "key"); state != StoreTimedOut {
		t.Errorf("state = %q, want the remembered %q", state, StoreTimedOut)
	}
	if calls := r.store.(*countingStore).calls; calls != 0 {
		t.Errorf("store calls = %d, want none before the retry interval", calls)
	}
}

// The end of a call is reported as the error of its context, not as a silent store.
func TestWithinReportsTheEndOfTheCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	release := make(chan struct{})
	defer close(release)

	_, err := within(ctx, func(context.Context) (string, error) {
		<-release
		return "", nil
	})

	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimedOut) {
		t.Errorf("within() = %v, want the cancellation", err)
	}
}
