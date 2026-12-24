package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// noUnlockAdvice fails when a view calls the vault locked or names the lock key as the way to unlock it.
func noUnlockAdvice(t *testing.T, what, view string) {
	t.Helper()
	for _, bad := range []string{"The vault is locked", "vault locked", "unlock vault", "to unlock it", "enter unlock"} {
		if strings.Contains(view, bad) {
			t.Errorf("%s contains %q:\n%s", what, bad, view)
		}
	}
}

// A vault process holds the vault open while this window has no key: the header says unlocked, and the
// sections that need the key say so in their own words and offer the passphrase for this window; enter opens
// the passphrase dialog and, once it is answered, the list.
func TestApprovalsSectionWithOnlyTheVaultProcessUnlocked(t *testing.T) {
	const passphrase = "correct horse battery staple"
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, _, _ := newApprovalFixture(t, dir, passphrase)

	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 28})
	m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
	openSectionByName(t, m, sectionApprovals)
	if m.screen == screenAdminAuth || m.adminAuth != nil {
		t.Fatal("merely opening the Approvals section asked for the passphrase")
	}
	if h := shown(m.vaultHeaderText()); !strings.Contains(h, "vault unlocked") {
		t.Fatalf("header = %q, want it to show unlocked", h)
	}
	view := screenOf(m)
	// The sentence of the empty list wraps inside the frame.
	prose := flatText(strings.NewReplacer("║", " ", "│", " ").Replace(view))
	for _, want := range []string{
		"unlocked in the vault process, but not in this window",
		"to enter the passphrase for this window",
		"enter passphrase for this window",
	} {
		if !strings.Contains(prose, want) {
			t.Errorf("the section lacks %q:\n%s", want, view)
		}
	}
	noUnlockAdvice(t, "the Approvals section", view)

	pump(t, m, "enter")
	unlockWithAdminPassphrase(t, m, passphrase)
	if m.screen != screenList || m.section != sectionApprovals {
		t.Fatalf("screen after the passphrase = %v section %v, want the Approvals list", m.screen, m.section)
	}
	if len(m.names) != 1 || m.names[0] != "personal" {
		t.Errorf("Approvals lists %v, want personal", m.names)
	}
}

func TestTokensSectionWithOnlyTheVaultProcessUnlocked(t *testing.T) {
	store, dir, v := newTokenFixture(t)
	fixtureToken(t, v, "kunde-a-ci", nil, "personal")
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 28})
	m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))

	openSectionByName(t, m, sectionTokens)
	view := screenOf(m)
	for _, want := range []string{"unlocked in the vault process, but not in this window", "enter passphrase for this window"} {
		if !strings.Contains(view, want) {
			t.Errorf("the section lacks %q:\n%s", want, view)
		}
	}
	noUnlockAdvice(t, "the Tokens section", view)
	if strings.Contains(view, "kunde-a-ci") {
		t.Errorf("the section lists a token without a key:\n%s", view)
	}

	pump(t, m, "enter")
	unlockWithAdminPassphrase(t, m, tokenPassphrase)
	if !slices.Equal(m.names, []string{"kunde-a-ci"}) {
		t.Fatalf("Tokens lists %v after the passphrase, want kunde-a-ci", m.names)
	}
}

func TestOverviewAndRenameSearchWithOnlyTheVaultProcessUnlocked(t *testing.T) {
	store, dir, _ := newTokenFixture(t)
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})

	m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
	if got := m.unavailableWord(); got != tr(tOverviewVaultProcessOnly) {
		t.Errorf("overview word = %q, want %q", got, tr(tOverviewVaultProcessOnly))
	}
	m.section = sectionApprovals
	m.openFindings()
	if !strings.Contains(m.said(), "unlocked in the vault process, but not in this window") || strings.Contains(m.said(), "unlocks it") {
		t.Errorf("rename search status = %q", m.said())
	}
	noUnlockAdvice(t, "the rename search status", m.said())

	// The same window with no vault process keeps the old texts.
	m.Update(processAnswer(m, vaultproc.Status{}, vaultproc.ErrNotRunning))
	if got := m.unavailableWord(); got != tr(tOverviewVaultLocked) {
		t.Errorf("overview word locked = %q, want %q", got, tr(tOverviewVaultLocked))
	}
	m.openFindings()
	if !strings.Contains(m.said(), "The vault is locked") {
		t.Errorf("rename search status locked = %q", m.said())
	}
}

// The real locked state, no vault process: the old text and key hint stay.
func TestApprovalsAndTokensKeepTheLockedTextWithoutAVaultProcess(t *testing.T) {
	store, dir, _ := newTokenFixture(t)
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 28})
	m.Update(processAnswer(m, vaultproc.Status{}, vaultproc.ErrNotRunning))
	for _, s := range []section{sectionApprovals, sectionTokens} {
		openSectionByName(t, m, s)
		view := screenOf(m)
		for _, want := range []string{"The vault is locked", "to unlock it", "enter unlock"} {
			if !strings.Contains(view, want) {
				t.Errorf("%v lacks %q:\n%s", s, want, view)
			}
		}
	}
}

// The key hint group for this state is translated like every other group of the key line.
func TestProcessOnlyKeyHintIsTranslated(t *testing.T) {
	store, dir, _ := newTokenFixture(t)
	for _, s := range []section{sectionApprovals, sectionTokens} {
		useLanguage(t, i18n.German)
		m := openApprovalModel(t, store, dir)
		m.Update(tea.WindowSizeMsg{Width: 200, Height: 28})
		m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
		openSectionByName(t, m, s)
		view := screenOf(m)
		if !strings.Contains(view, "enter Passphrase für dieses Fenster") || strings.Contains(view, "passphrase for this window") {
			t.Errorf("%v: German key line lacks the translated group:\n%s", s, view)
		}
	}
}

// While only the vault process holds the vault, the Vault page asks for this window's passphrase instead of
// advising the lock key, which would lock the vault; a wrong or cancelled passphrase changes nothing.
func TestVaultPageWithOnlyTheVaultProcessUnlocked(t *testing.T) {
	store, dir, _ := newTokenFixture(t)
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	m.Update(processAnswer(m, vaultproc.Status{}, vaultproc.ErrNotRunning))
	openSectionByName(t, m, sectionVault)
	if view := screenOf(m); !strings.Contains(view, "ctrl+l unlocks it") {
		t.Fatalf("the locked page lacks the unlock hint:\n%s", view)
	}

	// The process appears while the page is open.
	m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
	view := screenOf(m)
	for _, want := range []string{"unlocked in the vault process, not in this window", "window passphrase"} {
		if !strings.Contains(view, want) {
			t.Errorf("the page lacks %q:\n%s", want, view)
		}
	}
	noUnlockAdvice(t, "the Vault page", view)
	noLockKeyAdvice(t, m.fields)

	focusRole(t, m, "window passphrase")
	pump(t, m, "enter")
	typeText(t, m, "not the passphrase")
	pump(t, m, "enter")
	if m.screen != screenAdminAuth || m.fail == "" {
		t.Fatalf("a wrong passphrase: screen %v, fail %q", m.screen, m.fail)
	}
	pump(t, m, "esc")
	if m.screen != screenForm || !m.vaultProcessOnly() || m.settingsShown != nil {
		t.Fatalf("after a wrong passphrase and esc: screen %v, process only %v", m.screen, m.vaultProcessOnly())
	}

	focusRole(t, m, "window passphrase")
	pump(t, m, "enter")
	unlockWithAdminPassphrase(t, m, tokenPassphrase)
	if m.screen != screenForm || m.settingsShown == nil || !m.vaultProcessUnlocked {
		t.Fatalf("after the passphrase: screen %v, settings %v, process %v", m.screen, m.settingsShown, m.vaultProcessUnlocked)
	}
	if slices.ContainsFunc(m.fields, func(f field) bool {
		return f.label == windowKeyLabel || f.label == idleTimeoutLabel && f.readOnly
	}) {
		t.Error("the passphrase row is still offered or the settings are still read-only")
	}
}

// Locking the vault from this window brings the unlock hint back to the open page.
func TestVaultPageShowsTheUnlockHintAgainAfterLocking(t *testing.T) {
	store, dir, _ := newTokenFixture(t)
	m := openApprovalModel(t, store, dir)
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	m.Update(processAnswer(m, vaultproc.Status{PID: 4100}, nil))
	openSectionByName(t, m, sectionVault)
	m.Update(vaultLockedMsg{})
	if view := screenOf(m); !strings.Contains(view, "ctrl+l unlocks it") || strings.Contains(view, "window passphrase") {
		t.Fatalf("after locking the vault the page lacks the unlock hint:\n%s", view)
	}
}

// noLockKeyAdvice fails when a row names the lock key.
func noLockKeyAdvice(t *testing.T, fields []field) {
	t.Helper()
	for _, f := range fields {
		if text := f.hint + f.detail; strings.Contains(text, "ctrl+l") || strings.Contains(text, "{lock}") {
			t.Errorf("row %q advises the lock key: %q", f.label, text)
		}
	}
}
