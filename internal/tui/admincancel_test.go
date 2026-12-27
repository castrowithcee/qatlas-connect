package tui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const cancelPassphrase = "correct horse battery staple"

// cancelModel is an editor over an encrypted vault, with a second service "zeta" nothing uses.
func cancelModel(t *testing.T) *Model {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, _ := newApprovalFixture(t, dir, cancelPassphrase)
	for _, name := range []string{"alpha", "zeta"} {
		mustNoError(t, cfg.SetService(name, config.Service{Provider: "bookstack", BaseURL: "https://" + name + ".example.invalid"}))
	}
	mustNoError(t, store.Save(cfg))
	return openApprovalModel(t, store, dir)
}

// askDelete selects a service, confirms its deletion, and types the passphrase. It returns the check that is
// still running.
func askDelete(t *testing.T, m *Model, name string) tea.Cmd {
	t.Helper()
	m.list.Select(kittui.ItemID(name))
	press(t, m, "d", "y")
	return sendPassphrase(t, m)
}

func sendPassphrase(t *testing.T, m *Model) tea.Cmd {
	t.Helper()
	if m.screen != screenAdminAuth && m.screen != screenVaultUnlock {
		t.Fatalf("screen %v, want a passphrase dialog", m.screen)
	}
	typeText(t, m, cancelPassphrase)
	_, check := m.Update(keyMsg("enter"))
	if check == nil {
		t.Fatal("enter started no check")
	}
	return check
}

func assertNoEffect(t *testing.T, m *Model, services int) {
	t.Helper()
	if len(m.cfg.Services) != services {
		t.Errorf("services = %v, want all %d", m.entryNames(sectionServices), services)
	}
	if m.adminSessionActive() {
		t.Error("the cancelled dialog started an admin session")
	}
	if m.vaultBusy || m.busy != "" {
		t.Errorf("still busy: %v %q", m.vaultBusy, m.busy)
	}
}

func TestCancelledPassphraseCheckDeletesNothing(t *testing.T) {
	m := cancelModel(t)
	openSectionByName(t, m, sectionServices)
	services := len(m.cfg.Services)
	check := askDelete(t, m, "alpha")
	press(t, m, "esc")
	m.list.Select("zeta")
	deliver(m, check)

	assertNoEffect(t, m, services)
	if m.screen != screenList {
		t.Errorf("screen %v, want the list", m.screen)
	}
}

func TestCancelledPassphraseCheckAfterTheFormIsClosed(t *testing.T) {
	m := cancelModel(t)
	openEntryForm(t, m, sectionServices, "alpha")
	services := len(m.cfg.Services)
	press(t, m, "ctrl+s")
	check := sendPassphrase(t, m)
	press(t, m, "esc", "esc")
	if m.screen != screenList {
		t.Fatalf("screen %v, want the list", m.screen)
	}
	deliver(m, check)
	assertNoEffect(t, m, services)
}

func TestReopenedDialogIgnoresTheCancelledCheck(t *testing.T) {
	m := cancelModel(t)
	openSectionByName(t, m, sectionServices)
	services := len(m.cfg.Services)
	check := askDelete(t, m, "alpha")
	press(t, m, "esc")
	m.list.Select("alpha")
	press(t, m, "d", "y")
	if m.screen != screenAdminAuth {
		t.Fatalf("screen %v, want the dialog again", m.screen)
	}
	deliver(m, check)
	assertNoEffect(t, m, services)
	if m.screen != screenAdminAuth || m.adminAuth == nil {
		t.Fatalf("screen %v, want the second dialog still open", m.screen)
	}

	deliver(m, sendPassphrase(t, m))
	if _, there := m.cfg.Services["alpha"]; there || len(m.cfg.Services) != services-1 {
		t.Errorf("services = %v, want only alpha deleted by the second dialog", m.entryNames(sectionServices))
	}
}

// The confirmed entry is deleted also where the selection moved under the open dialog.
func TestConfirmedEntryIsDeletedNotTheSelectedOne(t *testing.T) {
	m := cancelModel(t)
	openSectionByName(t, m, sectionServices)
	check := askDelete(t, m, "alpha")
	m.list.Select("zeta")
	deliver(m, check)
	_, alpha := m.cfg.Services["alpha"]
	_, zeta := m.cfg.Services["zeta"]
	if alpha || !zeta {
		t.Errorf("services = %v, want alpha deleted and zeta kept", m.entryNames(sectionServices))
	}
}

func TestCancelledUnlockStartsNoSession(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		m := cancelModel(t)
		openSectionByName(t, m, sectionServices)
		services := len(m.cfg.Services)
		press(t, m, "ctrl+l")
		check := sendPassphrase(t, m)
		press(t, m, "esc")
		want := screenList
		if reopen {
			m.openVaultUnlockPrompt(m.screen)
			want = screenVaultUnlock
		}
		deliver(m, check)
		assertNoEffect(t, m, services)
		if m.screen != want {
			t.Errorf("reopened %v: screen %v, want %v", reopen, m.screen, want)
		}
	}
}
