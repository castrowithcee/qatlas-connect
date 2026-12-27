package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const (
	missingPhrase = "missing-phrase-1"
	leftOverValue = "left-over-value-4c21"
	freshValue    = "new-value-77aa"
)

// leftOverVault is an editor over an installation of an earlier release, whose vault never got a passphrase and
// holds a secret of the credential reader.
type leftOverVault struct {
	t       *testing.T
	m       *Model
	secrets *secret.Resolver
	dir     string
}

// newLeftOverVault configures the connection wiki that reads the secret, or nothing where connected is false.
func newLeftOverVault(t *testing.T, connected bool) *leftOverVault {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	secrets, _ := newVaultResolver(t, vaulttest.Unencrypted(t, dir,
		vaulttest.Secret{Credential: "reader", Role: "token-id", Value: leftOverValue}))
	cfg := newTestConfig(t)
	cfg.Defaults.SecretStore = config.CredentialTypeVault
	if connected {
		mustNoError(t, cfg.SetService("wiki", config.Service{Provider: "bookstack", BaseURL: "https://wiki.example.invalid"}))
		mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "bookstack", Type: config.CredentialTypeVault}))
		mustNoError(t, cfg.SetConnection("wiki", config.Connection{Service: "wiki", Credential: "reader"}))
	}
	mustNoError(t, store.Save(cfg))
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return &leftOverVault{t: t, m: m, secrets: secrets, dir: dir}
}

// plain is the content of the vault document without a passphrase, "" once it is gone.
func (l *leftOverVault) plain() string {
	l.t.Helper()
	data, err := os.ReadFile(filepath.Join(l.dir, vault.DirName, "secrets.json"))
	if err != nil && !os.IsNotExist(err) {
		l.t.Fatal(err)
	}
	return string(data)
}

// wantAsked fails unless the prompt for the missing passphrase is open and says why.
func (l *leftOverVault) wantAsked() {
	l.t.Helper()
	view := strings.Join(strings.Fields(screenOf(l.m)), " ")
	if l.m.screen != screenVaultOffer || !strings.Contains(view, "no passphrase yet") {
		l.t.Fatalf("screen = %v fail %q, want the prompt for the missing passphrase:\n%s", l.m.screen, l.m.fail, screenOf(l.m))
	}
}

func (l *leftOverVault) answer() {
	l.t.Helper()
	for range 2 {
		typeText(l.t, l.m, missingPhrase)
		pump(l.t, l.m, "enter")
	}
	if keepRecoveryKey(l.t, l.m) == "" {
		l.t.Fatalf("no recovery key was shown: %q", l.m.fail)
	}
	if l.m.fail != "" {
		l.t.Fatalf("setting the passphrase reported %q", l.m.fail)
	}
}

// wantTakenOver fails unless the vault is encrypted and holds want by role of the credential reader.
func (l *leftOverVault) wantTakenOver(want map[string]string) {
	l.t.Helper()
	if l.plain() != "" {
		l.t.Error("secrets.json is still there")
	}
	fresh := vault.New(l.dir)
	if _, err := fresh.Unlock(missingPhrase); err != nil {
		l.t.Fatal(err)
	}
	for role, value := range want {
		if got, found, _, err := fresh.Get("reader", role, nil); err != nil || !found || got != value {
			l.t.Errorf("%s = found %v, %v, want the stored value", role, found, err)
		}
	}
}

// The editor starts with the prompt for the missing passphrase. Leaving it changes nothing and the editor
// works on; setting it keeps every secret and approves the connection that reads them.
func TestStartAsksForTheMissingPassphrase(t *testing.T) {
	l := newLeftOverVault(t, true)
	before := l.plain()
	// What an encrypted vault of an earlier key left beside the document is kept, and named afterwards.
	mustNoError(t, os.WriteFile(filepath.Join(l.dir, vault.DirName, "previous.age"), []byte("earlier"), 0o600))
	deliver(l.m, l.m.Init())
	l.wantAsked()
	pump(t, l.m, "esc")
	if l.m.screen != screenNav || l.m.fail != "" || l.plain() != before {
		t.Fatalf("esc = screen %v fail %q, vault unchanged %v", l.m.screen, l.m.fail, l.plain() == before)
	}
	if line := headerLine(l.m); !strings.Contains(line, "vault: no passphrase") {
		t.Errorf("header = %q, want the missing passphrase", line)
	}

	deliver(l.m, l.m.Init())
	l.wantAsked()
	l.answer()
	if l.m.screen != screenNav || !strings.Contains(l.m.said(), "wiki") {
		t.Errorf("screen %v status %q, want the start with the approved connection named", l.m.screen, l.m.said())
	}
	if kept := l.secrets.Vault().EarlierVaults(); len(kept) != 1 || !strings.Contains(l.m.said(), kept[0]) {
		t.Errorf("status %q, want the directory of the earlier vault, one of %v", l.m.said(), kept)
	}
	l.wantTakenOver(map[string]string{"token-id": leftOverValue})
	resolved, err := l.m.cfg.Resolve("wiki", "")
	mustNoError(t, err)
	mustNoError(t, l.secrets.Usable(t.Context(), resolved))
}

// A vault with a passphrase, or none at all, asks nothing at the start.
func TestStartAsksNothingOfOtherVaults(t *testing.T) {
	locked, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", false)
	none, _, _ := newModel(t)
	for name, m := range map[string]*Model{"locked": locked, "none": none} {
		if m.Init(); m.screen == screenVaultOffer {
			t.Errorf("%s: the editor asks for a new passphrase", name)
		}
	}
}

// Storing or removing a secret asks for the missing passphrase first: leaving the prompt writes nothing, and
// setting it goes on with what was asked for.
func TestWritingASecretAsksForTheMissingPassphrase(t *testing.T) {
	store := func(l *leftOverVault) {
		focusRole(t, l.m, "token-secret")
		press(t, l.m, "enter")
		typeText(t, l.m, freshValue)
		pump(t, l.m, "enter")
	}
	remove := func(l *leftOverVault) {
		focusRole(t, l.m, "token-id")
		press(t, l.m, "d")
		pump(t, l.m, "y")
	}
	for name, tt := range map[string]struct {
		act  func(*leftOverVault)
		want map[string]string
		gone string
	}{
		"store":  {store, map[string]string{"token-id": leftOverValue, "token-secret": freshValue}, "none"},
		"remove": {remove, nil, "token-id"},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLeftOverVault(t, true)
			before := l.plain()
			editEntry(t, l.m, "reader")
			tt.act(l)
			l.wantAsked()
			pump(t, l.m, "esc")
			if l.plain() != before {
				t.Fatal("leaving the prompt changed the vault")
			}
			for l.m.screen != screenForm {
				pump(t, l.m, "esc")
			}
			tt.act(l)
			l.wantAsked()
			l.answer()
			l.wantTakenOver(tt.want)
			if _, found, _, err := l.secrets.Vault().Get("reader", tt.gone, nil); err != nil || found {
				t.Errorf("%s = found %v, %v, want none", tt.gone, found, err)
			}
			if strings.Contains(screenOf(l.m), freshValue) || strings.Contains(l.m.said(), leftOverValue) {
				t.Error("a secret is on the screen")
			}
		})
	}
}

// The guided setup, a payload secret and an import with secrets ask for the missing passphrase before they
// write anything, and then finish.
func TestSavesWithSecretsAskForTheMissingPassphrase(t *testing.T) {
	for name, tt := range map[string]struct {
		start func(t *testing.T, l *leftOverVault)
		saved func(cfg *config.Config) bool
	}{
		"guided setup": {func(t *testing.T, l *leftOverVault) {
			openSectionByName(t, l.m, sectionConnections)
			l.m.screen = screenList
			walkSetupFrom(t, l.m, "g", setupSteps-1)
			pump(t, l.m, "ctrl+s")
		}, func(cfg *config.Config) bool { return cfg.Connections["personal"].Service != "" }},
		"payload secret": {func(t *testing.T, l *leftOverVault) {
			h := &payloadHarness{m: l.m, store: l.m.store, secrets: l.secrets}
			h.startPayload(t, "billing", storageVault, "login")
			h.addField(t, "username", canaryPayload)
			h.press(t, "ctrl+s")
		}, func(cfg *config.Config) bool { return cfg.Credentials["billing"].Forward }},
		"import": {func(t *testing.T, l *leftOverVault) {
			path := importFixture(t, exportEncrypted)
			l.m.screen = screenList
			v := &exportViews{t: t, m: l.m}
			v.startImport("")
			v.importTo(importPreview, path, true, 0)
			v.pump("ctrl+s")
		}, func(cfg *config.Config) bool { return cfg.Connections["docs"].Service != "" }},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLeftOverVault(t, false)
			before := l.plain()
			tt.start(t, l)
			l.wantAsked()
			load := func() *config.Config {
				cfg, err := l.m.store.Load()
				mustNoError(t, err)
				return cfg
			}
			if l.plain() != before || tt.saved(load()) {
				t.Fatal("something was written before the passphrase was set")
			}
			l.answer()
			if !tt.saved(load()) {
				t.Errorf("nothing was saved after setting the passphrase: screen %v status %q", l.m.screen, l.m.said())
			}
			if l.plain() != "" {
				t.Error("secrets.json is still there")
			}
		})
	}
}
