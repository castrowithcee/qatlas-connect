package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const firstSecretPassphrase = "correct horse battery staple"

// typeFirstPassphrase answers the prompt for a new vault's passphrase, typed twice, and the view of its recovery
// key, which it returns, empty where none was shown.
func typeFirstPassphrase(t *testing.T, m *Model) (recoveryKey string) {
	t.Helper()
	for range 2 {
		typeText(t, m, firstSecretPassphrase)
		pump(t, m, "enter")
	}
	return keepRecoveryKey(t, m)
}

// keepRecoveryKey answers the view of a new recovery key, where it is open, once its keys were quiet long enough,
// and returns the key.
func keepRecoveryKey(t *testing.T, m *Model) string {
	t.Helper()
	if m.recovery == nil {
		return ""
	}
	key, problem, now := m.recovery.key, m.recovery.problem, m.now
	at := m.timeNow().Add(time.Second)
	m.now = func() time.Time { return at }
	defer func() { m.now = now }()
	if problem != "" {
		t.Fatalf("no recovery key: %s", problem)
	}
	pump(t, m, "y")
	if m.recovery != nil {
		t.Fatal("the view of the recovery key is still open after its answer")
	}
	return key
}

// unlockedVault is the vault below dir, unlocked with the passphrase typeFirstPassphrase gave it.
func unlockedVault(t *testing.T, dir string) *vault.Vault {
	t.Helper()
	v := vault.New(dir)
	_, err := v.Unlock(firstSecretPassphrase)
	mustNoError(t, err)
	return v
}

// The first secret stored for a credential in the secret dialog does not approve a connection that was in
// the configuration before: it stays open, the status line points to the approvals, and a read of its secret
// ends with approval-required.
func TestFirstSecretLeavesAnExistingConnectionOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	cfg := newTestConfig(t)
	mustNoError(t, cfg.SetService("wiki", config.Service{Provider: "bookstack", BaseURL: "https://wiki.example.invalid"}))
	mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "bookstack", Type: config.CredentialTypeVault}))
	mustNoError(t, cfg.SetConnection("foreign", config.Connection{
		Service: "wiki", Credential: "reader", Effects: []config.Effect{config.EffectRead},
	}))
	mustNoError(t, store.Save(cfg))
	// The vault is encrypted and holds a secret of another credential only.
	setup, _ := newVaultResolver(t, dir)
	mustNoError(t, setup.SetVault("other", "token-id", "synthetic-other",
		func(string) (string, error) { return firstSecretPassphrase, nil }))

	m := openApprovalModel(t, store, dir)
	openSectionByName(t, m, sectionCredentials)
	pump(t, m, "enter")
	focusRole(t, m, "token-id")
	press(t, m, "enter")
	typeText(t, m, "synthetic-first-secret")
	pump(t, m, "enter")
	unlockWithAdminPassphrase(t, m, firstSecretPassphrase)

	if m.fail != "" {
		t.Fatalf("storing the secret reported %q", m.fail)
	}
	if want := tr(tApprovalSecretOpen, 1, sectionApprovals.ref()); !strings.Contains(m.said(), want) {
		t.Errorf("status = %q, want it to contain %q", m.said(), want)
	}
	if isApproved(t, dir, firstSecretPassphrase, m.cfg, "foreign") {
		t.Fatal("the first secret approved a connection that was already configured")
	}
	reader, _ := newResolver(t, dir, nil)
	v := vault.New(dir)
	if _, err := v.Unlock(firstSecretPassphrase); err != nil {
		t.Fatal(err)
	}
	resolved, err := m.cfg.Resolve("foreign", "")
	mustNoError(t, err)
	var refused *secret.ApprovalRequiredError
	_, err = reader.WithVault(v, nil).Resolve(secret.ForConnection(context.Background(), resolved),
		"reader", resolved.Secrets, "token-id")
	if !errors.As(err, &refused) {
		t.Errorf("Resolve() = %v, want approval-required", err)
	}
}

// Switching a connection to a vault credential in its own form does not approve what was added to it outside
// while nothing asked for an approval: it stays open and the status line points to the approvals.
func TestSwitchingAConnectionToTheVaultLeavesItOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, _ := newApprovalFixture(t, dir, firstSecretPassphrase)
	mustNoError(t, cfg.SetCredential("vars", config.Credential{Provider: "bookstack", Type: config.CredentialTypeEnv,
		Values: map[string]string{"token-id": "WIKI_ID", "token-secret": "WIKI_SECRET"}}))
	mustNoError(t, cfg.SetConnection("personal", config.Connection{Service: "wiki", Credential: "vars",
		Effects: []config.Effect{config.EffectRead, config.EffectDelete}}))
	mustNoError(t, store.Save(cfg))

	m := openApprovalModel(t, store, dir)
	openEntryForm(t, m, sectionConnections, "personal")
	focusField(t, m, "credential")
	selectChoice(t, m, "reader")
	press(t, m, "ctrl+s")
	unlockWithAdminPassphrase(t, m, firstSecretPassphrase)

	if m.fail != "" || m.cfg.Connections["personal"].Credential != "reader" {
		t.Fatalf("the switch was not saved: %q", m.fail)
	}
	if want := tr(tApprovalFirstVaultRead, "personal", sectionApprovals.ref()); !strings.Contains(m.said(), want) {
		t.Errorf("status = %q, want it to contain %q", m.said(), want)
	}
	if isApproved(t, dir, firstSecretPassphrase, m.cfg, "personal") {
		t.Error("switching the connection to the vault approved it unseen")
	}
}

// The guided setup, which creates service, credential, secret and connection in one go, still approves
// the new connection.
func TestGuidedSetupStillApprovesTheNewConnection(t *testing.T) {
	reg := capability.NewRegistry()
	mustNoError(t, reg.RegisterProvider(config.ProviderMetadata{
		ID: "site", Name: "Site",
		SecretRoles: []config.SecretRole{{Name: "token", Description: "site token"}},
		Target:      config.TargetMetadata{Label: "target"},
	}, nil))
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), reg)
	setup, _ := newVaultResolver(t, dir)
	mustNoError(t, setup.SetVault("other", "token", "synthetic-other",
		func(string) (string, error) { return firstSecretPassphrase, nil }))

	m := openApprovalModel(t, store, dir)
	walkOptionalSetup(t, m)
	focusField(t, m, storageLabel)
	selectChoice(t, m, storageVault)
	focusField(t, m, "token")
	typeText(t, m, canarySiteToken)
	press(t, m, "ctrl+s", "ctrl+s", "ctrl+s")
	pump(t, m, "ctrl+s")
	unlockWithAdminPassphrase(t, m, firstSecretPassphrase)
	if m.fail != "" || m.wizard.saved != "site" {
		t.Fatalf("the setup is not saved: fail %q, saved %q", m.fail, m.wizard.saved)
	}
	saved, err := store.Load()
	mustNoError(t, err)
	if !isApproved(t, dir, firstSecretPassphrase, saved, "site") {
		t.Errorf("the connection of the guided setup is not approved, status %q", m.said())
	}
}

// The first secret needs a passphrase: enter on the empty prompt refuses and writes nothing, and so does
// leaving it.
func TestFirstSecretRefusesAnEmptyPassphrase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := newTestStore(t, filepath.Join(dir, "config.yaml"))
	cfg := newTestConfig(t)
	mustNoError(t, cfg.SetCredential("reader", config.Credential{Provider: "bookstack", Type: config.CredentialTypeVault}))
	mustNoError(t, store.Save(cfg))
	secrets, _ := newVaultResolver(t, dir)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	openSectionByName(t, m, sectionCredentials)
	pump(t, m, "enter")
	focusRole(t, m, "token-id")
	press(t, m, "enter")
	typeText(t, m, "synthetic-first-secret")
	pump(t, m, "enter")
	if m.screen != screenVaultOffer {
		t.Fatalf("screen %v fail %q, want the passphrase prompt", m.screen, m.fail)
	}
	pump(t, m, "enter")
	if m.screen != screenVaultOffer || m.fail != tr(tPassphraseEmpty) {
		t.Fatalf("screen %v fail %q, want the refusal in the open prompt", m.screen, m.fail)
	}
	pump(t, m, "esc")
	if state, err := secrets.Vault().State(); err != nil || state != vault.StateAbsent {
		t.Errorf("State() = %v, %v, want absent: nothing is written", state, err)
	}
}
