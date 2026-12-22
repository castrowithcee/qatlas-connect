package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// assertDrawsWithoutTheVault draws the screen once and then fails when a further draw, or input that only
// moves, asks for the vault again.
func assertDrawsWithoutTheVault(t *testing.T, m *Model, counted *countedVault, what string) {
	t.Helper()
	m.render()
	for step, act := range map[string]func(){
		"a second draw":  func() {},
		"a key":          func() { press(t, m, "down", "up") },
		"a mouse motion": func() { m.Update(tea.MouseMotionMsg{X: 10, Y: 10}) },
		"the wheel":      func() { m.Update(tea.MouseWheelMsg{X: 10, Y: 10, Button: tea.MouseWheelDown}) },
	} {
		before := counted.asked
		act()
		m.render()
		if n := counted.asked - before; n != 0 {
			t.Errorf("%s: %s asked for the vault %d times, want none", what, step, n)
		}
	}
}

func TestDrawingWithoutAChangeNeverReadsTheVault(t *testing.T) {
	m, counted := vaultScaleModel(t, 4, 3, 2)
	for name, s := range vaultScaleSections {
		m.openSection(s)
		if m.render(); counted.asked == 0 {
			t.Fatalf("%s: the vault was never asked, so the counter proves nothing", name)
		}
		assertDrawsWithoutTheVault(t, m, counted, name)
	}

	m.openSection(sectionCredentials)
	press(t, m, "/")
	m.render()
	before := counted.asked
	typeText(t, m, "cred-001")
	if m.render(); counted.asked != before {
		t.Errorf("typing a filter asked for the vault %d times, want none", counted.asked-before)
	}
	if got := shownEntries(m); len(got) != 1 {
		t.Errorf("the filter shows %v, want one entry", got)
	}
	press(t, m, "esc")
}

func TestDrawingFormsAndDetailsNeverReadsTheVault(t *testing.T) {
	m, counted := vaultScaleModel(t, 4, 3, 2)
	for name, c := range map[string]struct {
		s     section
		entry string
	}{
		"credential form": {sectionCredentials, "cred-001"}, "connection form": {sectionConnections, "conn-001"},
		"token detail": {sectionTokens, "token-01"}, "approval detail": {sectionApprovals, "conn-001"},
	} {
		m.openSection(c.s)
		m.screen = screenList
		selectRow(m, c.entry)
		press(t, m, "enter")
		if m.screen == screenList {
			t.Fatalf("%s: enter opened nothing", name)
		}
		assertDrawsWithoutTheVault(t, m, counted, name)
		m.abandon()
		m.approvalDetail, m.tokenDetail = "", ""
	}
	m.openSection(sectionVault)
	assertDrawsWithoutTheVault(t, m, counted, "vault form")
}

// Every step draws first, so what it shows afterwards cannot be what an earlier frame left behind.
func TestEveryChangeShowsInTheNextFrame(t *testing.T) {
	store, dir, v := newTokenFixture(t)
	fixtureToken(t, v, "kunde-a-ci", nil, "personal")
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	shows := func(step, want string, shown bool) {
		t.Helper()
		if view := screenOf(m); strings.Contains(view, want) != shown {
			t.Errorf("%s: %q shown = %v, want %v:\n%s", step, want, !shown, shown, view)
		}
	}

	openSectionByName(t, m, sectionTokens)
	shows("locked", "kunde-a-ci", false)
	pump(t, m, "enter")
	unlockWithAdminPassphrase(t, m, tokenPassphrase)
	shows("unlocked", "kunde-a-ci", true)

	// A saved form approves its connection; before, the change made it open.
	mustNoError(t, func() error { _, err := m.secrets.Vault().Revoke([]string{"personal"}); return err }())
	m.Update(vaultTickMsg{})
	shows("approval revoked elsewhere", "⚠", true)
	openEntryForm(t, m, sectionConnections, "personal")
	screenOf(m)
	pump(t, m, "f2")
	openSectionByName(t, m, sectionTokens)
	shows("saved and approved", "⚠", false)

	m.screen = screenList
	pump(t, m, "d")
	screenOf(m)
	pump(t, m, "y")
	shows("token revoked", "kunde-a-ci   ", false)

	openSectionByName(t, m, sectionCredentials)
	shows("unlocked", "token-id ✓", true)
	pump(t, m, "ctrl+l")
	screenOf(m)
	pump(t, m, "y")
	shows("locked", "token-id ✓", false)
	shows("locked", "token-id locked", true)
}

// The cache follows the state in memory it was read for, also where no message announced the change.
func TestVaultCacheIsOnlyUsedForItsState(t *testing.T) {
	m, _ := vaultScaleModel(t, 2, 2, 1)
	for name, change := range map[string]func(){
		"another configuration":     func() { m.cfg = m.cfg.Clone() },
		"the vault process":         func() { m.vaultProcessUnlocked = !m.vaultProcessUnlocked },
		"this window's key":         func() { m.beginWindowKey() },
		"the end of the admin time": func() { m.endAdminSession() },
	} {
		m.admin.Grant(1 << 40)
		kept := m.vaultRead()
		if m.vaultRead() != kept {
			t.Fatalf("%s: nothing was kept before the change", name)
		}
		if change(); m.vaultRead() == kept {
			t.Errorf("%s: the state from before it is still used", name)
		}
	}
}

// A message that may change something drops the cache, and nothing read while it is handled outlives it.
func TestHandlingAMessageReadsFresh(t *testing.T) {
	m, _ := vaultScaleModel(t, 2, 2, 1)
	for name, msg := range map[string]tea.Msg{"a tick": vaultTickMsg{}, "a result nobody named": struct{}{},
		"enter": keyMsg("enter"), "a letter outside a text line": keyMsg("a"),
		"a click": tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft}} {
		kept := m.vaultRead()
		end := m.handleFresh(msg)
		during := m.vaultRead()
		if during == kept || m.vaultRead() == during {
			t.Errorf("%s: a read while it is handled was kept", name)
		}
		if end(); m.vaultRead() == kept || m.vaultRead() == during || m.vaultRead() != m.vaultRead() {
			t.Errorf("%s: the next frame does not read once anew", name)
		}
	}
}

func TestVaultCacheHoldsNoTokenValue(t *testing.T) {
	store, dir, v := newTokenFixture(t)
	fixtureToken(t, v, "kunde-a-ci", nil, "personal")
	m := openApprovalModel(t, store, dir)
	openTokensUnlocked(t, m)
	pump(t, m, "enter")
	pump(t, m, "V")
	if !m.tokenValueShown() || !strings.Contains(screenOf(m), vault.TokenPrefix) {
		t.Fatal("the value is not shown, so the test proves nothing")
	}
	entries, _ := m.vaultRead().tokens()
	for _, entry := range entries {
		if entry.token.Value != "" {
			t.Errorf("the cache holds the value of %s", entry.token.Name)
		}
	}
}
