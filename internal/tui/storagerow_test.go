package tui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

func TestNewCredentialsGoToTheVaultByDefault(t *testing.T) {
	const passphrase = "hunter2"
	t.Run("credential form", func(t *testing.T) {
		m, store := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), passphrase, true)
		openSectionByName(t, m, sectionCredentials)
		pressNew(t, m)
		typeText(t, m, "reader")
		pump(t, m, "ctrl+s")
		unlockWithAdminPassphrase(t, m, passphrase)
		wantCredentialType(t, store, "reader", config.CredentialTypeVault)
	})
	t.Run("guided setup", func(t *testing.T) {
		m, store := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), passphrase, true)
		walkSetup(t, m, stepEffects+1)
		pump(t, m, "ctrl+s")
		unlockWithAdminPassphrase(t, m, passphrase)
		wantCredentialType(t, store, "reader", config.CredentialTypeVault)
	})
}

func wantCredentialType(t *testing.T, store *config.Store, name, want string) {
	t.Helper()
	cfg, err := store.Load()
	mustNoError(t, err)
	if got := cfg.Credentials[name].Type; got != want {
		t.Errorf("credential %s type = %q, want %q", name, got, want)
	}
}

func TestTheStorageRowStandsUnderAdvancedOnly(t *testing.T) {
	want := []string{storageVault, storageKeyring, storageEnv}
	check := func(t *testing.T, m *Model) {
		t.Helper()
		row := m.field(storageLabel)
		if row == nil || row.section != secAdvanced || row.value() != storageVault || !equalChoices(row.choices, want) {
			t.Fatalf("storage row = %+v, want the vault among %v under Advanced", row, want)
		}
		if !m.sectionClosed(secAdvanced) || strings.Contains(screenOf(m), tr(tSecretStorageVaultHint)) ||
			strings.Contains(ansi.Strip(screenOf(m)), labelText(storageLabel)+" ") {
			t.Errorf("the closed form shows the choice of the store:\n%s", screenOf(m))
		}
		focusField(t, m, storageLabel)
		if m.sectionClosed(secAdvanced) || !strings.Contains(screenOf(m), tr(tSecretStorageVaultHint)) {
			t.Errorf("the opened section does not show the row:\n%s", screenOf(m))
		}
	}
	t.Run("credential form", func(t *testing.T) {
		m, _ := defaultStoreModel(t, "", nil)
		openSectionByName(t, m, sectionCredentials)
		pressNew(t, m)
		check(t, m)
	})
	t.Run("guided setup", func(t *testing.T) {
		m, _ := defaultStoreModel(t, "", nil)
		walkSetup(t, m, stepCredential)
		check(t, m)
	})
}

func TestAnUnusableKeyringIsShownAndNotChosen(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, store := defaultStoreModel(t, config.CredentialTypeKeyring, secret.ErrUnavailable)
		sizedModel(m, 80, 30)
		openSectionByName(t, m, sectionCredentials)
		pressNew(t, m)
		if got := m.fieldValue(storageLabel); got != storageVault {
			t.Fatalf("a new credential starts on %q, want the vault", got)
		}
		if !strings.Contains(screenOf(m), tr(tStorageSwapped)) {
			t.Errorf("the form does not say that the vault was chosen:\n%s", screenOf(m))
		}
		focusField(t, m, storageLabel)
		press(t, m, "enter")
		if !strings.Contains(screenOf(m), tr(tImStoreNotAvailable)) {
			t.Errorf("the list does not show the keyring as not available:\n%s", screenOf(m))
		}
		press(t, m, "down", "enter")
		if got := m.fieldValue(storageLabel); got != storageVault || m.fail != tr(tDefaultStoreKeyringOff) {
			t.Errorf("choosing the keyring: %q, fail %q", got, m.fail)
		}
		// Left and right never change a value.
		focusField(t, m, storageLabel)
		press(t, m, "right", "left", "left")
		if got := m.fieldValue(storageLabel); got != storageVault {
			t.Fatalf("left and right changed the storage to %q", got)
		}

		// A credential that uses it keeps it.
		cfg, err := store.Load()
		mustNoError(t, err)
		cfg.Credentials = map[string]config.Credential{"old": {Type: config.CredentialTypeKeyring, Provider: "bookstack"}}
		m.cfg = cfg
		m.openForm("old")
		if got := m.fieldValue(storageLabel); got != storageKeyring {
			t.Fatalf("an existing keyring credential shows %q", got)
		}
		if !strings.Contains(screenOf(m), tr(tImStoreNotAvailable)) {
			t.Errorf("its keyring is not marked as not available:\n%s", screenOf(m))
		}
	})
}

// A check that answers after the form was built moves the preselection to the vault.
func TestALateKeyringAnswerMovesANewCredentialToTheVault(t *testing.T) {
	m, _ := defaultStoreModel(t, config.CredentialTypeKeyring, nil)
	m.openSection(sectionCredentials)
	m.openForm("")
	m.keepPristine()
	keyringCheckedMsg{secret.ErrUnavailable}.apply(m)
	if got := m.fieldValue(storageLabel); got != storageVault || m.formState() != m.pristine {
		t.Errorf("storage = %q, changed %v", got, m.formState() != m.pristine)
	}
}

func focusField(t *testing.T, m *Model, label string) {
	t.Helper()
	for pass := 0; pass < 2; pass++ {
		for i := 0; i <= len(m.fields); i++ {
			if m.fields[m.focus].label == label {
				return
			}
			press(t, m, "tab")
		}
		// A row of a closed section is reached the way a person reaches it: by jumping to the section, from
		// a row rather than a button.
		for m.formButtonFocused() {
			press(t, m, "tab")
		}
		for range sectionRank {
			press(t, m, "pgdown")
			if m.currentSection() == secAdvanced {
				break
			}
		}
	}
	t.Fatalf("the form has no field %q", label)
}
