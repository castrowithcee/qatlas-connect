package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const (
	firstValue  = "first value"
	secondValue = "second value"
)

// secretFormOf opens the form of the credential reader, which holds firstValue in the store credType names.
func secretFormOf(t *testing.T, credType string) (*Model, *config.Store, *secret.Resolver) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	secrets, _ := newVaultResolver(t, dir)
	vaulttest.Unencrypted(t, filepath.Dir(secrets.Vault().Dir()))
	mustNoError(t, secrets.SetVault("other", "role", "seed", nil))
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	if credType == config.CredentialTypeVault {
		addVaultCredential(t, m, "reader")
		vaulttest.Unencrypted(t, filepath.Dir(secrets.Vault().Dir()))
		mustNoError(t, secrets.SetVault("reader", "token-id", firstValue, nil))
	} else {
		addKeyringCredential(t, m, "reader")
		mustNoError(t, secrets.Set("reader", "token-id", firstValue))
	}
	editEntry(t, m, "reader")
	focusRole(t, m, "token-id")
	return m, store, secrets
}

// heldSecrets are the secrets of token-id each store holds, by store and credential name.
func heldSecrets(t *testing.T, secrets *secret.Resolver) map[string]string {
	t.Helper()
	held := map[string]string{}
	for _, name := range []string{"reader", "renamed"} {
		value, found, _, err := secrets.Vault().Get(name, "token-id", nil)
		mustNoError(t, err)
		if found {
			held["vault "+name] = value
		}
		if value, state := secrets.StoreValue(t.Context(), name, "token-id"); state == secret.StoreHolds {
			held["keyring "+name] = value
		}
	}
	return held
}

func TestASecretIsNotWrittenForACredentialChangedElsewhere(t *testing.T) {
	writes := map[string]func(t *testing.T, m *Model){
		"store": func(t *testing.T, m *Model) {
			press(t, m, "enter")
			typeText(t, m, secondValue)
			pump(t, m, "enter")
		},
		"remove": func(t *testing.T, m *Model) {
			press(t, m, "d")
			pump(t, m, "y")
		},
	}
	changes := map[string]func(cfg *config.Config, credType string) error{
		"renamed": func(cfg *config.Config, _ string) error {
			_, err := cfg.RenameCredential("reader", "renamed")
			return err
		},
		"moved": func(cfg *config.Config, credType string) error {
			cred := cfg.Credentials["reader"]
			cred.Type = config.CredentialTypeVault
			if credType == cred.Type {
				cred.Type = config.CredentialTypeKeyring
			}
			return cfg.SetCredential("reader", cred)
		},
		"unrelated": func(cfg *config.Config, _ string) error {
			return cfg.SetService("theirs", config.Service{Provider: "bookstack", BaseURL: "https://theirs.example.invalid"})
		},
	}
	for _, credType := range []string{config.CredentialTypeKeyring, config.CredentialTypeVault} {
		for write, act := range writes {
			for change, edit := range changes {
				t.Run(credType+" "+write+" "+change, func(t *testing.T) {
					m, store, secrets := secretFormOf(t, credType)
					mustNoError(t, store.Update(func(cfg *config.Config) error { return edit(cfg, credType) }))
					act(t, m)
					held := heldSecrets(t, secrets)
					if change == "unrelated" {
						want := map[string]string{"store": secondValue}[write]
						if m.fail != "" || held[credType+" reader"] != want {
							t.Errorf("fail %q, held %v, want the write done", m.fail, held)
						}
						return
					}
					if len(held) != 1 || held[credType+" reader"] != firstValue {
						t.Errorf("held = %v, want the earlier secret alone", held)
					}
					if m.status != "" || !strings.Contains(m.fail, "changed outside this editor") {
						t.Errorf("status %q, fail %q, want the conflict message", m.status, m.fail)
					}
					if _, listed := m.cfg.Credentials["renamed"]; m.screen != screenList || listed != (change == "renamed") {
						t.Errorf("screen %v, credentials %v, want the reloaded list", m.screen, m.cfg.Credentials)
					}
				})
			}
		}
	}
}
