package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const (
	forgottenOld = "synthetic-old-passphrase"
	forgottenNew = "synthetic-new-passphrase"
)

// forgottenModel is an editor over an encrypted vault with the recovery key it returns.
func forgottenModel(t *testing.T, unlocked bool) (m *Model, dir, key string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "qconnect")
	m, _ = newEncryptedVaultModel(t, dir, forgottenOld, unlocked)
	key, err := vault.New(dir).NewRecoveryKey(forgottenOld)
	mustNoError(t, err)
	sizedModel(m, 100, 30)
	return m, dir, key
}

// forgottenPrompt is a prompt that asks for the passphrase of the vault.
type forgottenPrompt struct {
	name     string
	unlocked bool
	open     func(t *testing.T, m *Model, ran *int)
	// asks says that the prompt is open again after the reset, to go on with what it was for.
	asks bool
}

func forgottenPrompts() []forgottenPrompt {
	admin := func(t *testing.T, m *Model, ran *int) {
		m.requireAdmin(func(manage.AdminProof) tea.Cmd { *ran++; return nil })
		m.syncQuestion()
	}
	row := func(label string) func(*testing.T, *Model, *int) {
		return func(t *testing.T, m *Model, _ *int) {
			openVaultSection(t, m)
			focusRole(t, m, label)
			press(t, m, "enter")
		}
	}
	return []forgottenPrompt{
		{"unlock", false, func(t *testing.T, m *Model, _ *int) { press(t, m, "ctrl+l") }, true},
		{"change with a locked vault", false, admin, true},
		{"change with an open vault", true, admin, true},
		{"change passphrase", false, row("change passphrase"), false},
		{"recovery key", false, row(removeRecoveryKeyLabel), true},
	}
}

// glued is text without blanks, since screenText joins the lines of a wrapped one.
func glued(text string) string { return strings.Join(strings.Fields(text), "") }

func passphraseOpens(dir, passphrase string) bool {
	return vault.New(dir).VerifyPassphrase(passphrase) == nil
}

func enterText(t *testing.T, m *Model, texts ...string) {
	t.Helper()
	for _, text := range texts {
		m.Update(tea.PasteMsg{Content: text})
		pump(t, m, "enter")
	}
}

// closeResetEnd answers the message of how the reset ended after the quiet moment it wants.
func closeResetEnd(t *testing.T, m *Model, step resetStep) {
	t.Helper()
	if m.reset == nil || m.reset.step != step {
		t.Fatalf("the end is not told: reset %v, error %q", m.reset != nil, m.fail)
	}
	at, now := m.timeNow().Add(time.Second), m.now
	m.now = func() time.Time { return at }
	defer func() { m.now = now }()
	pump(t, m, "enter")
	if m.reset != nil {
		t.Fatal("enter does not close the notice")
	}
}

func assertNothingTyped(t *testing.T, m *Model, texts ...string) {
	t.Helper()
	seen := ansi.Strip(m.render()) + m.said() + m.fail + m.busy + m.questionKey
	for _, text := range texts {
		if strings.Contains(seen, text) || m.question != nil && strings.Contains(m.question.Value(), text) {
			t.Error("something typed is still there")
		}
	}
	if r := m.reset; r != nil && r.step != resetNew && r.step != resetConfirm && r.key+r.next != "" {
		t.Error("the reset still holds what was typed")
	}
}

// assertAsksForTheNewPassphrase answers the open prompt with the old and then with the new passphrase.
func assertAsksForTheNewPassphrase(t *testing.T, m *Model) {
	t.Helper()
	at := m.screen
	enterText(t, m, forgottenOld)
	if m.screen != at || m.fail != tr(tPassphraseWrong) {
		t.Errorf("the old passphrase: screen %v, error %q", m.screen, m.fail)
	}
	enterText(t, m, forgottenNew)
	if m.screen == at || m.fail != "" || !m.adminSessionActive() {
		t.Errorf("the new passphrase does not go on: screen %v, error %q", m.screen, m.fail)
	}
}

// Every prompt for the passphrase leads to a new one. The key proves nothing: what was started runs only with the new
// passphrase, and no admin session begins before.
func TestEveryPassphrasePromptTakesAForgottenPassphrase(t *testing.T) {
	for _, prompt := range forgottenPrompts() {
		t.Run(prompt.name, func(t *testing.T) {
			m, dir, key := forgottenModel(t, prompt.unlocked)
			ran := 0
			prompt.open(t, m, &ran)
			if !strings.Contains(ansi.Strip(m.render()), "forgot it?") {
				t.Fatalf("the prompt does not offer the recovery key:\n%s", ansi.Strip(m.render()))
			}
			at := m.screen
			pump(t, m, "tab")
			enterText(t, m, key, forgottenNew, forgottenNew)
			assertNothingTyped(t, m, key, forgottenNew)
			closeResetEnd(t, m, resetDone)
			if passphraseOpens(dir, forgottenOld) || !passphraseOpens(dir, forgottenNew) {
				t.Fatal("the new passphrase does not replace the old one")
			}
			if ran != 0 || m.adminSessionActive() {
				t.Error("the recovery key counts as the passphrase of an admin")
			}
			if !prompt.asks {
				if m.screen != screenForm || m.vaultOffer != nil {
					t.Errorf("the change of the passphrase asks on: screen %v", m.screen)
				}
				return
			}
			if m.screen != at {
				t.Fatalf("screen %v, want the prompt again", m.screen)
			}
			assertAsksForTheNewPassphrase(t, m)
			if strings.HasPrefix(prompt.name, "change") && ran != 1 {
				t.Errorf("what was started ran %d times, want once", ran)
			}
		})
	}
}

// Without a recovery key the prompts lead to starting over instead, and what was typed there goes.
func TestNoPromptAsksForARecoveryKeyThatIsNotThere(t *testing.T) {
	for _, prompt := range forgottenPrompts()[:4] {
		m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), forgottenOld, prompt.unlocked)
		sizedModel(m, 100, 30)
		ran := 0
		prompt.open(t, m, &ran)
		typeText(t, m, "typed")
		pump(t, m, "tab")
		if m.reset != nil || m.startOver == nil || m.startOver.hasKey {
			t.Errorf("%s asks for a recovery key the vault does not have", prompt.name)
		}
		assertNothingTyped(t, m, "typed")
	}
	// A new passphrase has nothing to forget yet.
	m, _, _ := forgottenModel(t, true)
	m.startVaultNewPassphrase(forgottenOld)
	if q, _ := m.currentAsk(); len(q.answers) != 2 {
		t.Errorf("the prompt for a new passphrase has %d answers, want 2", len(q.answers))
	}
}

// A wrong key and one replaced or removed by another process change nothing; the person can try again where a try makes
// sense.
func TestAWrongRecoveryKeyChangesNothing(t *testing.T) {
	m, dir, first := forgottenModel(t, false)
	second, err := vault.New(dir).NewRecoveryKey(forgottenOld)
	mustNoError(t, err)
	press(t, m, "ctrl+l")
	pump(t, m, "tab")
	for _, wrong := range []string{"no key at all", first} {
		enterText(t, m, wrong, forgottenNew, forgottenNew)
		if m.reset == nil || m.reset.step != resetKey || m.fail != tr(tResetWrong) {
			t.Fatalf("a wrong key: error %q, want another try", m.fail)
		}
		assertNothingTyped(t, m, wrong, forgottenNew)
		if !passphraseOpens(dir, forgottenOld) {
			t.Fatal("a wrong key changed the passphrase")
		}
	}
	enterText(t, m, second, forgottenNew, forgottenOld)
	if m.fail != tr(tPassphraseMismatch) || m.reset.step != resetNew {
		t.Fatalf("two different passphrases: error %q", m.fail)
	}
	mustNoError(t, vault.New(dir).RemoveRecoveryKey(forgottenOld))
	enterText(t, m, forgottenNew, forgottenNew)
	if m.reset == nil || m.reset.step != resetLeft || !strings.Contains(glued(screenText(m)), glued(tr(tResetGone))) {
		t.Fatalf("a removed key is not told:\n%s", ansi.Strip(m.render()))
	}
	closeResetEnd(t, m, resetLeft)
	if m.screen != screenVaultUnlock {
		t.Fatalf("screen %v, want the prompt again", m.screen)
	}
	pump(t, m, "tab")
	wantStep(t, m, startOverAsk)
	pump(t, m, "n")
	enterText(t, m, forgottenOld)
	if m.screen == screenVaultUnlock || m.fail != "" {
		t.Errorf("the passphrase does not unlock any more: error %q", m.fail)
	}
}

// Going back at any step leads to the prompt and forgets what was typed; ctrl+c over an unsaved form asks on the form.
func TestLeavingTheResetForgetsWhatWasTyped(t *testing.T) {
	for step := range 3 {
		m, dir, key := forgottenModel(t, true)
		press(t, m, "ctrl+l", "n")
		ran := 0
		forgottenPrompts()[2].open(t, m, &ran)
		pump(t, m, "tab")
		enterText(t, m, []string{key, forgottenNew}[:step]...)
		m.Update(tea.PasteMsg{Content: forgottenNew})
		pump(t, m, "esc")
		if m.reset != nil || m.screen != screenAdminAuth || typedInput(m) != "" {
			t.Errorf("esc at step %d: reset %v, screen %v", step, m.reset != nil, m.screen)
		}
		assertNothingTyped(t, m, key, forgottenNew)
		if ran != 0 || !passphraseOpens(dir, forgottenOld) {
			t.Error("going back changed something")
		}
	}

	m, _, key := forgottenModel(t, true)
	openVaultSection(t, m)
	focusRole(t, m, idleTimeoutLabel)
	typeText(t, m, "1")
	pump(t, m, "ctrl+s")
	pump(t, m, "tab")
	enterText(t, m, key)
	pump(t, m, "ctrl+c")
	if m.reset == nil || m.screen == screenLeave {
		t.Fatalf("ctrl+c while a line is typed: reset %v, screen %v, want nothing to happen", m.reset != nil, m.screen)
	}
	pump(t, m, "esc", "esc")
	offText(t, m)
	pump(t, m, "ctrl+c")
	if m.reset != nil || m.screen != screenLeave || m.leaveFrom != screenForm {
		t.Errorf("ctrl+c: reset %v, screen %v from %v, want the question on the form", m.reset != nil, m.screen, m.leaveFrom)
	}
}

// While the new passphrase is written, no key answers and ctrl+c waits. An admin session that was open stays, as after a
// change of the passphrase.
func TestTheResetWaitsForItsWrite(t *testing.T) {
	m, _, key := forgottenModel(t, true)
	openVaultSection(t, m)
	proof, err := manage.VerifyPassphrase(m.secrets.Vault(), forgottenOld)
	mustNoError(t, err)
	m.startAdminSession(proof)
	focusRole(t, m, "change passphrase")
	pump(t, m, "enter", "tab")
	enterText(t, m, key, forgottenNew)
	m.Update(tea.PasteMsg{Content: forgottenNew})
	_, write := m.Update(keyMsg("enter"))
	assertNothingTyped(t, m, key, forgottenNew)
	for _, k := range []string{"esc", "enter", "tab"} {
		if _, cmd := m.Update(keyMsg(k)); cmd != nil || m.reset == nil || m.reset.step != resetRunning {
			t.Fatalf("%s answers while the passphrase is written", k)
		}
	}
	pump(t, m, "ctrl+c")
	if m.quitting || m.reset == nil {
		t.Fatal("ctrl+c cut the write off")
	}
	deliver(m, write)
	closeResetEnd(t, m, resetDone)
	if !m.adminSessionActive() {
		t.Error("the open admin session ended")
	}
}

// Every view of the way fits the smallest terminal with its answers, in both languages.
func TestTheResetFitsTheSmallestTerminal(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, _, key := forgottenModel(t, false)
		sizedModel(m, minimumWidth, minimumHeight)
		shows := func(texts ...string) {
			t.Helper()
			view := m.render()
			assertViewFits(t, view, minimumWidth, minimumHeight)
			flat := glued(screenText(m))
			for _, text := range texts {
				if !strings.Contains(flat, glued(text)) && !answersWith(m, text) {
					t.Errorf("the view does not show %q:\n%s", text, ansi.Strip(view))
				}
			}
		}
		forgotten, back := tr(hintLabelID("{next} forgotten")), tr(hintLabelID("{back} to the passphrase"))
		press(t, m, "ctrl+l")
		shows(forgotten)
		pump(t, m, "esc")
		ran := 0
		forgottenPrompts()[1].open(t, m, &ran)
		shows(forgotten)
		pump(t, m, "tab")
		shows(tr(tResetHint), back)
		enterText(t, m, "wrong", forgottenNew, forgottenNew)
		shows(tr(tResetHint), tr(tResetWrong), back)
		m.reset.notice = "the vault process was locked; " + tr(tVaultUnlockAgain)
		enterText(t, m, key)
		shows(tr(tVaultNewHint), back)
		enterText(t, m, forgottenNew)
		shows(tr(tVaultConfirmHint), back)
		enterText(t, m, forgottenNew)
		shows(tr(tResetDone), tr(tResetDoneNote), m.reset.notice, tr(hintLabelID("{enter} continue")))
	})
}

// A passphrase that changed while the machine key could not be renewed is told as changed, with what is left to do.
func TestAChangedPassphraseWithoutItsMachineKeyIsToldAsChanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	eachLanguage(t, func(t *testing.T) {
		m, dir, key := forgottenModel(t, true)
		v := vault.New(dir)
		_, err := v.Unlock(forgottenOld)
		mustNoError(t, err)
		settings, err := v.Settings()
		mustNoError(t, err)
		settings.KeepUnlocked = true
		mustNoError(t, v.SetSettings(settings))
		_, err = v.UnlockForVaultProcess(forgottenOld)
		mustNoError(t, err)
		path, err := vault.MachineKeyPath(v.Dir())
		mustNoError(t, err)
		// A directory in its place refuses the new machine key.
		mustNoError(t, os.Remove(path))
		mustNoError(t, os.MkdirAll(filepath.Join(path, "taken"), 0o700))

		openVaultSection(t, m)
		focusRole(t, m, "change passphrase")
		pump(t, m, "enter", "tab")
		enterText(t, m, key, forgottenNew, forgottenNew)
		if passphraseOpens(dir, forgottenOld) || !passphraseOpens(dir, forgottenNew) {
			t.Fatal("the new passphrase does not replace the old one")
		}
		for _, text := range []textID{tResetDone, tResetMachineKey} {
			if !strings.Contains(glued(screenText(m)), glued(tr(text))) {
				t.Errorf("the end does not tell %q:\n%s", tr(text), ansi.Strip(m.render()))
			}
		}
		closeResetEnd(t, m, resetDone)
		if m.vaultOffer != nil || m.screen != screenForm {
			t.Errorf("the change of the passphrase asks on: screen %v", m.screen)
		}
	})
}
