package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// startFirst opens an editor on dir the way Run does: with the introduction of a missing vault.
func startFirst(t *testing.T, dir string) *Model {
	t.Helper()
	secrets, _ := newVaultResolver(t, dir)
	m, err := buildModel(newTestStore(t, filepath.Join(dir, "config.yaml")), nil, secrets, nil)
	mustNoError(t, err)
	// The test builder opens on Services; Run opens on the Overview.
	m.section, m.firstStart = sectionOverview, true
	m.fillList()
	m.layoutWorkspace()
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

func vaultStateIn(t *testing.T, dir string) vault.State {
	t.Helper()
	state, err := vault.New(dir).State()
	mustNoError(t, err)
	return state
}

func TestFirstStartSetsUpTheVaultAndOffersTheSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := startFirst(t, dir)
	if m.screen != screenFirstVault {
		t.Fatalf("screen = %v, want the introduction", m.screen)
	}
	for _, want := range []string{"set up the vault", "recovery key", "If you lose both"} {
		if view := ansi.Strip(m.render()); !strings.Contains(view, want) {
			t.Errorf("introduction lacks %q:\n%s", want, view)
		}
	}
	pump(t, m, "enter")
	typeFirstPassphrase(t, m)
	if m.fail != "" {
		t.Fatalf("setting up the vault reported %q", m.fail)
	}
	if state := vaultStateIn(t, dir); state != vault.StateLocked {
		t.Fatalf("vault state = %q, want encrypted", state)
	}
	unlockedVault(t, dir)
	if !m.adminSessionActive() {
		t.Error("no admin session after the setup")
	}
	if m.wizard == nil || m.wizard.step != stepProvider {
		t.Errorf("the guided setup is not offered: screen %v", m.screen)
	}
}

func TestFirstStartRefusesAnEmptyOrDifferentPassphrase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := startFirst(t, dir)
	pump(t, m, "enter", "enter")
	if m.fail != tr(tPassphraseEmpty) {
		t.Errorf("fail = %q after an empty passphrase", m.fail)
	}
	typeText(t, m, firstSecretPassphrase)
	pump(t, m, "enter")
	typeText(t, m, "something else")
	pump(t, m, "enter")
	if m.fail != tr(tPassphraseMismatch) {
		t.Errorf("fail = %q after different passphrases", m.fail)
	}
	if state := vaultStateIn(t, dir); state != vault.StateAbsent {
		t.Errorf("vault state = %q, want none", state)
	}
}

func TestLeavingTheFirstStartKeepsTheStepAndTheNextStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := startFirst(t, dir)
	pump(t, m, "enter", "esc")
	if m.section != sectionOverview || m.screen != screenNav || m.firstVault != nil {
		t.Fatalf("after leaving: section %v screen %v", m.section, m.screen)
	}
	_, items, _ := m.overviewLines()
	first := len(m.overviewTiles())
	if len(items) <= first || items[first].text != tr(tStepFirstVault) {
		t.Fatalf("the first next step is not the vault: %+v", items)
	}
	if view := ansi.Strip(m.render()); !strings.Contains(view, "set up the vault") {
		t.Errorf("the Overview does not name the step:\n%s", view)
	}
	m.focusList()
	m.overviewCursor = first
	pump(t, m, "enter")
	if m.screen != screenFirstVault {
		t.Fatalf("the step opened screen %v", m.screen)
	}
	pump(t, m, "esc")
	if state := vaultStateIn(t, dir); state != vault.StateAbsent {
		t.Fatalf("vault state = %q, want none", state)
	}
	if next := startFirst(t, dir); next.screen != screenFirstVault {
		t.Errorf("the next start shows screen %v, want the introduction", next.screen)
	}
}

func TestFirstStartIsAbsentWithAVault(t *testing.T) {
	for name, make := range map[string]func(t *testing.T, dir string){
		"encrypted": func(t *testing.T, dir string) {
			mustNoError(t, vault.New(dir).Create(firstSecretPassphrase))
		},
		"unencrypted": func(t *testing.T, dir string) { vaulttest.Unencrypted(t, dir) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "qconnect")
			make(t, dir)
			m := startFirst(t, dir)
			if m.screen == screenFirstVault || m.firstVault != nil {
				t.Fatal("the introduction is shown")
			}
			for _, item := range m.overviewSteps() {
				if item.firstVault {
					t.Error("the Overview offers to set up the vault")
				}
			}
		})
	}
}

// The introduction is complete at 80 columns in both languages, with its key labels.
func TestFirstStartFitsEightyColumns(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m := startFirst(t, filepath.Join(t.TempDir(), "qconnect"))
		view := ansi.Strip(m.render())
		for _, line := range strings.Split(view, "\n") {
			if lipgloss.Width(line) > 80 {
				t.Errorf("line wider than 80: %q", line)
			}
		}
		if strings.Contains(view, "hint.") || !strings.Contains(view, tr(tFirstVaultTitle)) {
			t.Errorf("introduction:\n%s", view)
		}
	})
}
