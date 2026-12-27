package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// derivedCredentialModel holds the env credential reader, which names no provider while its only connection
// suggests bookstack, and opens its form.
func derivedCredentialModel(t *testing.T) (*Model, string) {
	t.Helper()
	m, store, path := newModel(t)
	if err := store.Update(func(cfg *config.Config) error {
		if err := cfg.SetService("wiki", config.Service{Provider: "bookstack", BaseURL: "https://wiki.example.invalid"}); err != nil {
			return err
		}
		if err := cfg.SetCredential("reader", config.Credential{Type: config.CredentialTypeEnv, Values: map[string]string{
			"token-id": "WIKI_ID", "token-secret": "WIKI_SECRET", "bot-token": "BOT"}}); err != nil {
			return err
		}
		return cfg.SetConnection("docs", config.Connection{Service: "wiki", Credential: "reader",
			Effects: []config.Effect{config.EffectRead}})
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.reloadConfig(); err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	openSectionByName(t, m, sectionCredentials)
	m.openForm("reader")
	if got := m.fieldValue(providerLabel); got != "bookstack" {
		t.Fatalf("the form shows provider %q, want the derived one", got)
	}
	return m, path
}

func TestSavingACredentialLeavesADerivedProviderOut(t *testing.T) {
	m, path := derivedCredentialModel(t)
	if state := m.formState(); rowsOf(state, "", nil) != state {
		t.Errorf("the form state does not split into rows: %q", state)
	}
	focusField(t, m, "token-id")
	typeText(t, m, "2")
	press(t, m, "ctrl+s")
	cfg, err := loadTestConfig(t, path)
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.Credentials["reader"]
	if got.Provider != "" {
		t.Errorf("provider = %q, want none: nobody chose it", got.Provider)
	}
	if got.Values["token-id"] != "WIKI_ID2" || got.Values["bot-token"] != "BOT" {
		t.Errorf("values = %v, want the edit saved and the role the form did not show kept", got.Values)
	}
}

func TestSavingACredentialKeepsTheChosenProvider(t *testing.T) {
	m, path := derivedCredentialModel(t)
	focusField(t, m, providerLabel)
	before := m.formState()
	chooseProvider(t, m, "bookstack")
	if m.formState() == before {
		t.Error("choosing the derived provider is no change to save")
	}
	press(t, m, "ctrl+s")
	cfg, err := loadTestConfig(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Credentials["reader"].Provider; got != "bookstack" {
		t.Errorf("provider = %q (fail %q), want the chosen bookstack", got, m.fail)
	}
}
