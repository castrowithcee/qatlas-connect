package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const firstSecretPassphrase = "correct horse battery staple"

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
	if want := tr(tApprovalSecretOpen, 1, sectionApprovals.ref()); !strings.Contains(m.status, want) {
		t.Errorf("status = %q, want it to contain %q", m.status, want)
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
	press(t, m, "tab")
	selectChoice(t, m, storageVault)
	press(t, m, "tab")
	typeText(t, m, canarySiteToken)
	press(t, m, "f2", "f2", "f2")
	pump(t, m, "f2")
	unlockWithAdminPassphrase(t, m, firstSecretPassphrase)
	if m.fail != "" || m.wizard.saved != "site" {
		t.Fatalf("the setup is not saved: fail %q, saved %q", m.fail, m.wizard.saved)
	}
	saved, err := store.Load()
	mustNoError(t, err)
	if !isApproved(t, dir, firstSecretPassphrase, saved, "site") {
		t.Errorf("the connection of the guided setup is not approved, status %q", m.status)
	}
}
