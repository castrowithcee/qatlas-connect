package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// readySecrets answers the check of the keyring with err.
type readySecrets struct {
	Secrets
	err error
}

func (s readySecrets) StoreReady(context.Context) error { return s.err }

func defaultStoreModel(t *testing.T, stored string, keyringErr error) (*Model, *config.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	cfg := newTestConfig(t)
	cfg.Defaults.SecretStore = stored
	mustNoError(t, store.Save(cfg))
	secrets, _ := newVaultResolver(t, dir)
	m, err := buildModel(store, nil, readySecrets{secrets, keyringErr}, nil)
	mustNoError(t, err)
	return sizedModel(m, 120, 40), store
}

func wantStored(t *testing.T, store *config.Store, want string) {
	t.Helper()
	cfg, err := store.Load()
	mustNoError(t, err)
	if cfg.Defaults.SecretStore != want {
		t.Errorf("defaults.secret_store = %q, want %q", cfg.Defaults.SecretStore, want)
	}
}

func TestDefaultStoreIsSetWithoutAConnectionAndNewCredentialsFollowIt(t *testing.T) {
	m, store := defaultStoreModel(t, "", nil)
	openSectionByName(t, m, sectionDefaults)
	pump(t, m, "up", "enter")
	if !strings.Contains(screenOf(m), "vault  [system keyring]") {
		t.Fatalf("after enter, fail %q:\n%s", m.fail, screenOf(m))
	}
	wantStored(t, store, config.CredentialTypeKeyring)

	openSectionByName(t, m, sectionCredentials)
	pressNew(t, m)
	if row := m.field(storageLabel); row == nil || row.value() != storageKeyring {
		t.Errorf("a new credential starts on %+v, want the keyring", row)
	}

	pump(t, m, "esc")
	openSectionByName(t, m, sectionDefaults)
	pump(t, m, "up", "enter")
	wantStored(t, store, config.CredentialTypeVault)
}

func TestDefaultStoreDoesNotOfferAKeyringThatCannotBeUsed(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, store := defaultStoreModel(t, config.CredentialTypeKeyring, secret.ErrUnavailable)
		openSectionByName(t, m, sectionDefaults)
		pump(t, m, "up")
		if got := screenOf(m); !strings.Contains(got, tr(tImStoreNotAvailable)+"]") {
			t.Fatalf("the saved keyring is not shown as chosen and not available:\n%s", got)
		}
		wantStored(t, store, config.CredentialTypeKeyring)

		pump(t, m, "enter")
		wantStored(t, store, config.CredentialTypeVault)
		pump(t, m, "enter")
		if m.fail != tr(tDefaultStoreKeyringOff) {
			t.Errorf("fail = %q, want the refusal", m.fail)
		}
		wantStored(t, store, config.CredentialTypeVault)
	})
}

func TestDefaultStoreWaitsForTheKeyringCheckOutsideTheEventLoop(t *testing.T) {
	m, store := defaultStoreModel(t, config.CredentialTypeVault, nil)
	// The command of the check is not run, so its answer is still missing.
	m.openSection(sectionDefaults)
	press(t, m, "up")
	press(t, m, "enter")
	if m.said() != tr(tDefaultStoreChecking) {
		t.Errorf("status = %q, want the check to be named", m.said())
	}
	wantStored(t, store, config.CredentialTypeVault)
}
