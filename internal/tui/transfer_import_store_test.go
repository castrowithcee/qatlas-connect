package tui

import (
	"context"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

func (b blockingSecrets) StoreReady(context.Context) error { return nil }
func (s scriptedSecrets) StoreReady(context.Context) error { return nil }

// storeImportTarget is an editor without a configuration, with an empty vault and a keyring that answers
// every call with keyringErr.
func storeImportTarget(t *testing.T, keyringErr error) *exportViews {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	secrets, mem := newVaultResolver(t, dir)
	mem.Fail(keyringErr)
	m, err := buildModel(newTestStore(t, filepath.Join(dir, "config.yaml")), nil, secrets, nil)
	mustNoError(t, err)
	saveKeyringDefault(t, m)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.screen = screenList
	return &exportViews{t: t, m: m}
}

// writeToNewVault writes the import on the preview into the vault, which gets its first passphrase, and checks
// where the secrets ended up.
func (v *exportViews) writeToNewVault() {
	v.t.Helper()
	v.pump("f2")
	if v.m.screen != screenVaultOffer {
		v.t.Fatalf("f2 = screen %v fail %q, want the vault passphrase offer", v.m.screen, v.m.fail)
	}
	for range 2 {
		v.type_("first-vault-pass")
		v.pump("enter")
	}
	v.wantImportStep(importResult)
	v.wantContains("secrets   written to the vault for: reader")
	cfg, err := v.m.store.Load()
	mustNoError(v.t, err)
	if got := cfg.Credentials["reader"].Type; got != config.CredentialTypeVault {
		v.t.Errorf("the imported credential has type %q, want vault", got)
	}
	if cfg.Defaults.SecretStore != config.CredentialTypeKeyring {
		v.t.Errorf("the import set the default store to %q", cfg.Defaults.SecretStore)
	}
}

func TestImportPreviewChoosesTheStoreOfTheSecrets(t *testing.T) {
	path := importFixture(t, exportEncrypted)
	v := storeImportTarget(t, nil)
	v.startImport("")
	v.importTo(importPreview, path, true, 0)
	v.wantContains("Secrets go to:  vault  [system keyring]", "its secrets go to the keyring")
	v.pump("right")
	v.wantContains("Secrets go to:  [vault]  system keyring", "its secrets go to the vault")
	v.pump("left")
	v.wantContains("[system keyring]")
	clickOn(t, v.m, "Secrets go to:")
	v.wantContains("[vault]")
	if cfg, err := v.m.store.Load(); err == nil && len(cfg.Credentials) > 0 {
		t.Fatal("choosing a store wrote the import")
	}
	v.writeToNewVault()
}

func TestImportPreviewOffersNoKeyringThatCannotBeUsed(t *testing.T) {
	path := importFixture(t, exportEncrypted)
	eachLanguage(t, func(t *testing.T) {
		v := storeImportTarget(t, secret.ErrUnavailable)
		v.startImport("")
		v.importTo(importPreview, path, true, 0)
		for _, key := range []string{"", "right", "left"} {
			if key != "" {
				v.pump(key)
				v.wantContains(tr(tImStoreKeyringOff))
			}
			v.wantContains("["+valueText(storageLabel, storageVault)+"]", tr(tImStoreNotAvailable), tr(tImStoreReplaced))
		}
	})
	v := storeImportTarget(t, secret.ErrUnavailable)
	v.startImport("")
	v.importTo(importPreview, path, true, 0)
	v.writeToNewVault()
}

func TestImportWithoutSecretsHasNoStoreRow(t *testing.T) {
	path := importFixture(t, exportWithout)
	v := storeImportTarget(t, secret.ErrUnavailable)
	v.startImport("")
	v.importTo(importPreview, path, false, 0)
	if row := v.m.importStoreRow(); row != "" {
		t.Errorf("an import without secrets shows %q", row)
	}
}

func TestImportOverSSHPointsToTheStoreRow(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "192.0.2.1 1 192.0.2.2 22")
	path := importFixture(t, exportEncrypted)
	v := storeImportTarget(t, nil)
	v.startImport("")
	v.importTo(importPreview, path, true, 0)
	v.wantContains(tr(tImLineWarnSSH)[len("warning   "):][:60], "←/→ secret store")
	v.pump("right")
	for _, line := range v.m.imp.lines {
		if line == tr(tImLineWarnSSH) {
			t.Error("the warning about the keyring stays although the vault is chosen")
		}
	}
}
