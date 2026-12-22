package tui

import (
	"errors"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// vaultCheckFlows are the actions of the vault form that check the current passphrase first.
var vaultCheckFlows = []string{"change passphrase", "turn off encryption", migrateFlow}

const migrateFlow = "migrate credentials.yaml"

// vaultCheckModel is an editor over an encrypted vault, with a credentials.yaml left to migrate. The vault is
// unlocked, which an admin session needs, except for the migration, which checks the passphrase of a locked one.
func vaultCheckModel(t *testing.T, flow string) *Model {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, _, _ := newApprovalFixture(t, dir, cancelPassphrase)
	writeLegacyCredentialsYAML(t, dir, map[string]map[string]string{"reader": {"token-secret": t.Name()}})
	m := openApprovalModel(t, store, dir)
	if flow != migrateFlow {
		_, err := m.secrets.Vault().Unlock(cancelPassphrase)
		mustNoError(t, err)
	}
	openVaultSection(t, m)
	return m
}

// startVaultCheck sends typed as the current passphrase of flow and returns the check that is still running.
func startVaultCheck(t *testing.T, m *Model, flow, typed string) tea.Cmd {
	t.Helper()
	focusRole(t, m, flow)
	press(t, m, "enter")
	if m.screen != screenVaultOffer {
		t.Fatalf("screen %v, want the passphrase prompt", m.screen)
	}
	typeText(t, m, typed)
	_, check := m.Update(keyMsg("enter"))
	if check == nil || !m.vaultBusy {
		t.Fatal("enter started no check")
	}
	return check
}

func assertVaultCheckDropped(t *testing.T, m *Model, want screen) {
	t.Helper()
	if m.screen != want || m.vaultOffer != nil || m.decryptConfirm || m.migratePlanConfirm {
		t.Errorf("screen %v offer %v decrypt %v migrate %v, want screen %v and no question",
			m.screen, m.vaultOffer != nil, m.decryptConfirm, m.migratePlanConfirm, want)
	}
	if m.adminSessionActive() {
		t.Error("the check of a form that was left started an admin session")
	}
	if m.vaultBusy || m.busy != "" || m.fail != "" {
		t.Errorf("busy %v %q fail %q, want none", m.vaultBusy, m.busy, m.fail)
	}
}

func TestLeftVaultFormDropsThePassphraseCheck(t *testing.T) {
	for _, flow := range vaultCheckFlows {
		for _, typed := range []string{cancelPassphrase, "not the real passphrase"} {
			t.Run(flow+"/"+typed, func(t *testing.T) {
				m := vaultCheckModel(t, flow)
				check := startVaultCheck(t, m, flow, typed)
				press(t, m, "esc")
				if m.screen != screenNav {
					t.Fatalf("screen %v, want the form left", m.screen)
				}
				openSectionByName(t, m, sectionServices)
				deliver(m, check)
				assertVaultCheckDropped(t, m, screenList)
			})
		}
	}
}

func TestReopenedVaultFormIgnoresTheOldPassphraseCheck(t *testing.T) {
	for _, flow := range vaultCheckFlows {
		t.Run(flow, func(t *testing.T) {
			m := vaultCheckModel(t, flow)
			old := startVaultCheck(t, m, flow, cancelPassphrase)
			press(t, m, "esc")
			openVaultSection(t, m)
			focusRole(t, m, flow)
			press(t, m, "enter")
			if m.screen != screenForm {
				t.Fatalf("screen %v, want a second check refused while the first one runs", m.screen)
			}
			deliver(m, old)
			assertVaultCheckDropped(t, m, screenForm)

			deliver(m, startVaultCheck(t, m, flow, cancelPassphrase))
			if m.screen != screenVaultOffer && m.screen != screenConfirm {
				t.Errorf("screen %v, want the new check to go on", m.screen)
			}
			if flow != migrateFlow && !m.adminSessionActive() {
				t.Error("the new check started no admin session")
			}
		})
	}
}

// startMigratePlan starts the migration over a locked or an unlocked vault and returns the plan that is still
// being made.
func startMigratePlan(t *testing.T, m *Model, locked bool) tea.Cmd {
	t.Helper()
	var plan tea.Cmd
	if locked {
		_, plan = m.Update(startVaultCheck(t, m, migrateFlow, cancelPassphrase)())
	} else {
		focusRole(t, m, migrateFlow)
		_, plan = m.Update(keyMsg("enter"))
	}
	if plan == nil || !m.vaultBusy || m.screen != screenForm {
		t.Fatalf("no plan is being made: busy %v screen %v fail %q", m.vaultBusy, m.screen, m.fail)
	}
	return plan
}

func assertMigratePlanDropped(t *testing.T, m *Model, want screen) {
	t.Helper()
	if m.screen != want || m.migratePlanConfirm || m.migrate != nil {
		t.Errorf("screen %v migrate %v, want screen %v and no overview", m.screen, m.migratePlanConfirm, want)
	}
	if m.vaultBusy || m.busy != "" || m.fail != "" || m.status != "" {
		t.Errorf("busy %v %q fail %q status %q, want none", m.vaultBusy, m.busy, m.fail, m.status)
	}
}

func TestLeftVaultFormDropsTheMigratePlan(t *testing.T) {
	for name, locked := range map[string]bool{"locked": true, "unlocked": false} {
		model := func(t *testing.T) *Model {
			m := vaultCheckModel(t, migrateFlow)
			if !locked {
				_, err := m.secrets.Vault().Unlock(cancelPassphrase)
				mustNoError(t, err)
				m.startAdminSession()
				openVaultSection(t, m)
			}
			return m
		}
		t.Run(name+"/other section", func(t *testing.T) {
			m := model(t)
			plan := startMigratePlan(t, m, locked)
			press(t, m, "esc")
			openSectionByName(t, m, sectionServices)
			deliver(m, plan)
			assertMigratePlanDropped(t, m, screenList)
		})
		t.Run(name+"/failed plan", func(t *testing.T) {
			m := model(t)
			msg := startMigratePlan(t, m, locked)().(planVaultMigrateMsg)
			msg.err = errors.New("plan failed")
			press(t, m, "esc")
			openSectionByName(t, m, sectionServices)
			m.Update(msg)
			assertMigratePlanDropped(t, m, screenList)
		})
		t.Run(name+"/reopened form", func(t *testing.T) {
			m := model(t)
			plan := startMigratePlan(t, m, locked)
			press(t, m, "esc")
			openVaultSection(t, m)
			deliver(m, plan)
			assertMigratePlanDropped(t, m, screenForm)
		})
		t.Run(name+"/form kept open", func(t *testing.T) {
			m := model(t)
			deliver(m, startMigratePlan(t, m, locked))
			if m.screen != screenConfirm || !m.migratePlanConfirm {
				t.Errorf("screen %v fail %q, want the overview", m.screen, m.fail)
			}
		})
	}
}
