package secret

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

// fakeKeyring replaces the platform store for one test: entries by service and key, never the keyring of
// the machine the test runs on. The logic under test is the same for Secret Service, the Windows Credential
// Manager, and the macOS Keychain, which differ only below these three calls.
type fakeKeyring struct {
	mu      sync.Mutex
	entries map[[2]string]string
}

func useFakeKeyring(t *testing.T) *fakeKeyring {
	t.Helper()
	fake := &fakeKeyring{entries: map[[2]string]string{}}
	saved := []any{storeReady, keyringGet, keyringSet, keyringDelete}
	storeReady = func(context.Context) error { return nil }
	keyringGet = func(service, key string) (string, error) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		value, ok := fake.entries[[2]string{service, key}]
		if !ok {
			return "", keyring.ErrNotFound
		}
		return value, nil
	}
	keyringSet = func(service, key, value string) error {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.entries[[2]string{service, key}] = value
		return nil
	}
	keyringDelete = func(service, key string) error {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if _, ok := fake.entries[[2]string{service, key}]; !ok {
			return keyring.ErrNotFound
		}
		delete(fake.entries, [2]string{service, key})
		return nil
	}
	t.Setenv(StoreSelector, StoreAuto)
	t.Cleanup(func() {
		storeReady = saved[0].(func(context.Context) error)
		keyringGet = saved[1].(func(string, string) (string, error))
		keyringSet = saved[2].(func(string, string, string) error)
		keyringDelete = saved[3].(func(string, string) error)
	})
	return fake
}

func (f *fakeKeyring) get(service, key string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.entries[[2]string{service, key}]
	return value, ok
}

// Entries under the service of the versions before the rename are another program's: they are neither read
// nor deleted.
func TestSystemStoreLeavesTheServiceBeforeTheRenameAlone(t *testing.T) {
	const earlier = "qatlas-cli"
	fake := useFakeKeyring(t)
	fake.entries[[2]string{earlier, "crm/token"}] = "old"
	s := systemStore{}

	if value, err := s.Get(context.Background(), "crm/token"); !errors.Is(err, ErrNoEntry) || value != "" {
		t.Errorf("Get() = %q, %v, want ErrNoEntry", value, err)
	}
	if _, ok := fake.get(StoreService, "crm/token"); ok {
		t.Error("the read wrote an entry")
	}
	if err := s.Delete("crm/token"); !errors.Is(err, ErrNoEntry) {
		t.Errorf("Delete() error = %v, want ErrNoEntry", err)
	}
	if err := s.Set("crm/token", "new"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("crm/token"); err != nil {
		t.Fatal(err)
	}
	if got, _ := fake.get(earlier, "crm/token"); got != "old" {
		t.Errorf("entry under %s = %q, want it untouched", earlier, got)
	}
}
