//go:build linux || darwin

package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// newVaultModel is an editor over dir, which holds no vault, with a runtime directory of its own.
func newVaultModel(t *testing.T, dir string, cfg *config.Config) *Model {
	t.Helper()
	runtimeDir, err := os.MkdirTemp("", "qv")
	mustNoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	mustNoError(t, store.Save(cfg))
	secrets, _ := newVaultResolver(t, dir)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	return m
}

// typeSecretOf stores value for role in the secret dialog of the credential whose form is open.
func typeSecretOf(t *testing.T, m *Model, role, value string) {
	t.Helper()
	focusRole(t, m, role)
	press(t, m, "enter")
	typeText(t, m, value)
	pump(t, m, "enter")
}

// firstSecretRoutes are the ways a first secret creates the vault, each up to the prompt for its passphrase.
var firstSecretRoutes = map[string]func(t *testing.T, dir string) *Model{
	"credential": func(t *testing.T, dir string) *Model {
		m := newVaultModel(t, dir, newTestConfig(t))
		addVaultCredential(t, m, "reader")
		typeSecretOf(t, m, "token-id", "synthetic-first")
		return m
	},
	"payload": func(t *testing.T, dir string) *Model {
		h := &payloadHarness{m: newVaultModel(t, dir, newTestConfig(t))}
		h.startPayload(t, "billing", storageVault, "login")
		h.addField(t, "username", canaryPayload)
		h.press(t, "ctrl+s")
		return h.m
	},
	"setup": func(t *testing.T, dir string) *Model {
		m := newVaultModel(t, dir, newTestConfig(t))
		walkSetup(t, m, stepSummary)
		pump(t, m, "ctrl+s")
		return m
	},
	"migration": func(t *testing.T, dir string) *Model {
		cfg := newTestConfig(t)
		mustNoError(t, cfg.SetCredential("reader", config.Credential{Type: config.CredentialTypeKeyring}))
		m := newVaultModel(t, dir, cfg)
		writeLegacyCredentialsYAML(t, dir, map[string]map[string]string{"reader": {"token-id": "synthetic-first"}})
		openVaultSection(t, m)
		focusRole(t, m, "migrate credentials.yaml")
		pump(t, m, "enter", "y")
		return m
	},
	"import": func(t *testing.T, dir string) *Model {
		path := importFixture(t, exportEncrypted)
		cfg := newTestConfig(t)
		cfg.Defaults.SecretStore = config.CredentialTypeVault
		m := newVaultModel(t, dir, cfg)
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		m.screen = screenList
		v := &exportViews{t: t, m: m}
		v.startImport("")
		v.importTo(importPreview, path, true, 0)
		v.pump("ctrl+s")
		return m
	},
}

// saveFirstSecret takes route to its end and checks that the vault holds what it stored.
func saveFirstSecret(t *testing.T, route func(*testing.T, string) *Model) (*Model, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := route(t, dir)
	if m.screen != screenVaultOffer {
		t.Fatalf("screen %v, error %q, want the prompt for the passphrase", m.screen, m.fail)
	}
	if typeFirstPassphrase(t, m) == "" {
		t.Fatalf("no recovery key was shown: %q", m.fail)
	}
	if m.fail != "" || m.vaultBusy || m.busy != "" {
		t.Fatalf("after the save: error %q, busy %v %q", m.fail, m.vaultBusy, m.busy)
	}
	v := unlockedVault(t, dir)
	reader, err := v.HasEntry("reader")
	mustNoError(t, err)
	billing, err := v.HasEntry("billing")
	mustNoError(t, err)
	if !reader && !billing {
		t.Fatal("the vault does not hold the first secret")
	}
	return m, dir
}

func TestAVaultMadeByAFirstSecretIsHandedToAVaultProcess(t *testing.T) {
	for name, route := range firstSecretRoutes {
		t.Run(name, func(t *testing.T) {
			withStartableVaultProcess(t)
			m, dir := saveFirstSecret(t, route)
			client, err := vaultproc.ProcessClientOf(vault.New(dir))
			mustNoError(t, err)
			status, err := client.Status(context.Background())
			if err != nil {
				t.Fatalf("Status() = %v, want the vault open for calls", err)
			}
			if m.vaultSeenPID != status.PID {
				t.Errorf("the window follows process %d, want %d", m.vaultSeenPID, status.PID)
			}
		})
	}
}

// A process that does not start is a warning beside what the save said, and only the save that made the vault
// tries it.
func TestAFirstSecretStaysWithoutAVaultProcess(t *testing.T) {
	start, starts := startVaultProcessFn, 0
	t.Cleanup(func() { startVaultProcessFn = start })
	startVaultProcessFn = func(context.Context, string, vault.Snapshot, *vaultproc.Client) (vaultproc.Status, error) {
		starts++
		return vaultproc.Status{}, errors.New("no process today")
	}
	m, _ := saveFirstSecret(t, firstSecretRoutes["credential"])
	for _, want := range []string{tr(tSecretStoredInTheVault, "reader", "token-id"), "no process today"} {
		if !strings.Contains(m.said(), want) {
			t.Errorf("status = %q, want it to contain %q", m.said(), want)
		}
	}
	typeSecretOf(t, m, "token-secret", "synthetic-second")
	unlockWithAdminPassphrase(t, m, firstSecretPassphrase)
	if m.fail != "" || !strings.Contains(m.said(), tr(tSecretStoredInTheVault, "reader", "token-secret")) {
		t.Fatalf("storing a second secret: error %q, status %q", m.fail, m.said())
	}
	if starts != 1 {
		t.Errorf("%d starts of a vault process, want one", starts)
	}
}

// A first secret that fails before it creates the vault leaves no hand-off behind for a later save.
func TestAFailedFirstSecretLeavesNoHandOff(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := firstSecretRoutes["credential"](t, dir)
	mustNoError(t, m.store.Save(newTestConfig(t))) // the credential is gone meanwhile
	typeFirstPassphrase(t, m)
	if m.fail == "" || vaultStateIn(t, dir) != vault.StateAbsent {
		t.Fatalf("error %q, vault %v, want a refused save and no vault", m.fail, vaultStateIn(t, dir))
	}
	if m.newVault != "" {
		t.Error("a hand-off still waits for a vault that was not created")
	}
}
