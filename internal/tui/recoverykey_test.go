package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// askedForVault opens the first vault of an editor on dir up to the view of its recovery key.
func askedForVault(t *testing.T, dir string) *Model {
	t.Helper()
	m := startFirst(t, dir)
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	pump(t, m, "enter")
	if m.recovery == nil || m.recovery.key == "" {
		t.Fatalf("no recovery key is shown: screen %v, error %q", m.screen, m.fail)
	}
	return m
}

// clockOf gives m a clock that stands still until the returned function moves it.
func clockOf(m *Model) func(time.Duration) {
	at := time.Now()
	m.now = func() time.Time { return at }
	return func(d time.Duration) { at = at.Add(d) }
}

// screenText is what the open dialog shows, or the whole screen where it takes all of it, without line breaks, so a
// wrapped key is one text.
func screenText(m *Model) string {
	var b strings.Builder
	for _, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if from, to := strings.Index(line, "║"), strings.LastIndex(line, "║"); from < to {
			line = line[from:to]
		}
		b.WriteString(strings.Trim(line, " ║▐▕"))
	}
	return b.String()
}

// resets reports whether key sets a new passphrase for the vault below dir.
func resets(t *testing.T, dir, key string) bool {
	t.Helper()
	const fresh = "synthetic-fresh-passphrase"
	v := vault.New(dir)
	if err := v.ResetPassphrase(key, fresh); err != nil {
		t.Logf("ResetPassphrase: %v", err)
		return false
	}
	return vault.New(dir).VerifyPassphrase(fresh) == nil
}

func TestTheRecoveryKeyIsShownOnceBeforeTheSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := askedForVault(t, dir)
	if m.wizard != nil {
		t.Error("the guided setup started over the recovery key")
	}
	key := keepRecoveryKey(t, m)
	if m.wizard == nil || m.wizard.step != stepProvider {
		t.Errorf("the guided setup does not follow: screen %v", m.screen)
	}
	if strings.Contains(screenText(m), key) || strings.Contains(m.questionKey, key) {
		t.Error("the key is still there after the answer")
	}
	if !resets(t, dir, key) {
		t.Error("the shown key does not reset the passphrase")
	}
}

// However the vault gets its first passphrase, its recovery key follows, and then what the person had started.
func TestTheRecoveryKeyFollowsTheFirstSecretAndTheOldVault(t *testing.T) {
	for name, open := range map[string]func(t *testing.T, dir string) *Model{
		"first secret": func(t *testing.T, dir string) *Model {
			store := newTestStore(t, filepath.Join(dir, "config.yaml"))
			mustNoError(t, store.Save(newTestConfig(t)))
			secrets, _ := newVaultResolver(t, dir)
			m, err := buildModel(store, nil, secrets, nil)
			mustNoError(t, err)
			addVaultCredential(t, m, "reader")
			focusRole(t, m, "token-id")
			press(t, m, "enter")
			typeText(t, m, "synthetic-first")
			pump(t, m, "enter")
			return m
		},
		"old vault without a passphrase": func(t *testing.T, dir string) *Model {
			vaulttest.Unencrypted(t, dir, vaulttest.Secret{Credential: "reader", Role: "token-id", Value: "synthetic-first"})
			return startFirst(t, dir)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "qconnect")
			m := open(t, dir)
			if m.screen != screenVaultOffer {
				t.Fatalf("screen %v, error %q, want the prompt for the passphrase", m.screen, m.fail)
			}
			for range 2 {
				typeText(t, m, firstSecretPassphrase)
				pump(t, m, "enter")
			}
			if m.recovery == nil {
				t.Fatalf("no recovery key is shown: error %q", m.fail)
			}
			key := keepRecoveryKey(t, m)
			if held, err := unlockedVault(t, dir).HasEntry("reader"); err != nil || !held {
				t.Errorf("HasEntry() = %v, %v, want the secret", held, err)
			}
			if !resets(t, dir, key) {
				t.Error("the shown key does not reset the passphrase")
			}
		})
	}
}

// Only the answer, given after a quiet moment, closes the view: no other key, no key still held, no idle time and
// no lock of the vault. ctrl+c asks first.
func TestOnlyTheAnswerClosesTheRecoveryKey(t *testing.T) {
	m := startFirst(t, filepath.Join(t.TempDir(), "qconnect"))
	move := clockOf(m)
	pump(t, m, "enter")
	for range 2 {
		typeText(t, m, firstSecretPassphrase)
		pump(t, m, "enter")
	}
	key := m.recovery.key
	open := func(after string) {
		t.Helper()
		if m.recovery == nil || m.quitting || !strings.Contains(screenText(m), key) {
			t.Fatalf("the key is gone after %s", after)
		}
	}
	for range 10 {
		pump(t, m, "y")
		move(400 * time.Millisecond)
	}
	open("a held y")
	pump(t, m, "enter", "esc", "n", "q", "ctrl+l", "1", "tab")
	open("other keys")
	move(48 * time.Hour)
	pumpTick(m)
	open("two days")
	m.secrets.Vault().Forget()
	pumpTick(m)
	open("a locked vault")
	pump(t, m, "ctrl+c")
	open("ctrl+c")
	if !strings.Contains(m.said(), tr(tQuitWaitRecovery)) {
		t.Errorf("ctrl+c says %q", m.said())
	}
	pump(t, m, "f9")
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Keep the recovery key") {
		t.Errorf("the help does not explain the view:\n%s", view)
	}
	pump(t, m, "esc")
	open("the help")
	move(time.Second)
	pump(t, m, "y")
	if m.recovery != nil {
		t.Error("the answer does not close the view")
	}
}

func pumpTick(m *Model) { deliver(m, func() tea.Msg { return vaultTickMsg{} }) }

// The whole key is on the screen at 40x15, without scrolling, and its answer beside it.
func TestTheRecoveryKeyFitsTheSmallestTerminal(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m := askedForVault(t, filepath.Join(t.TempDir(), "qconnect"))
		for _, size := range [][2]int{{40, 15}, {80, 24}, {150, 42}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := m.render()
			assertViewFits(t, view, size[0], size[1])
			if !strings.Contains(screenText(m), m.recovery.key) {
				t.Errorf("%dx%d does not show the whole key", size[0], size[1])
			}
			answer := strings.Fields(tr(hintLabelID("{yes} written down")))[0]
			if !strings.Contains(ansi.Strip(view), answer) {
				t.Errorf("%dx%d does not show the answer", size[0], size[1])
			}
		}
	})
}

// Without a recovery key the vault and the first secret stay, the view names the way to one, and the setup goes on.
func TestAFailedRecoveryKeyLeavesTheVault(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := startFirst(t, dir)
	move := clockOf(m)
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	_, create := m.Update(keyMsg("enter"))
	created := create().(vaultActionMsg)
	created.passphrase = "not the passphrase"
	deliver(m, func() tea.Msg { return created })
	if m.recovery == nil || m.recovery.key != "" {
		t.Fatal("the failure is not shown")
	}
	if view := ansi.Strip(m.render()); !strings.Contains(view, "recovery-key create") {
		t.Errorf("the view does not name the way to a key:\n%s", view)
	}
	pump(t, m, "enter")
	if m.recovery == nil {
		t.Error("the enter of the passphrase answers the failure")
	}
	move(time.Second)
	pump(t, m, "enter")
	if m.recovery != nil || m.wizard == nil {
		t.Errorf("the guided setup does not follow: screen %v", m.screen)
	}
	unlockedVault(t, dir)
}

// Another program that made the vault and its key while the prompt was open keeps its key, whether its passphrase
// is the one typed here or not.
func TestTheKeyOfAnotherProgramStays(t *testing.T) {
	for name, passphrase := range map[string]string{"same passphrase": firstSecretPassphrase, "another": "another-passphrase"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "qconnect")
			store := newTestStore(t, filepath.Join(dir, "config.yaml"))
			mustNoError(t, store.Save(newTestConfig(t)))
			secrets, _ := newVaultResolver(t, dir)
			m, err := buildModel(store, nil, secrets, nil)
			mustNoError(t, err)
			addVaultCredential(t, m, "reader")
			focusRole(t, m, "token-id")
			press(t, m, "enter")
			typeText(t, m, "synthetic-first")
			pump(t, m, "enter")
			other := vault.New(dir)
			mustNoError(t, other.Create(passphrase))
			key, err := other.NewRecoveryKey(passphrase)
			mustNoError(t, err)
			for range 2 {
				typeText(t, m, firstSecretPassphrase)
				pump(t, m, "enter")
			}
			if m.recovery != nil {
				t.Error("a view of a recovery key opened")
			}
			if !resets(t, dir, key) {
				t.Error("the key of the other program opens nothing any more")
			}
		})
	}
}

// A ctrl+c pressed while the key is made does not turn the next one, on the view, into quitting.
func TestCtrlCWhileTheKeyIsMadeDoesNotCountForTheView(t *testing.T) {
	m := startFirst(t, filepath.Join(t.TempDir(), "qconnect"))
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	pump(t, m, "enter")
	typeText(t, m, firstSecretPassphrase)
	_, create := m.Update(keyMsg("enter"))
	_, making := m.Update(create())
	m.Update(keyMsg("ctrl+c"))
	deliver(m, making)
	pump(t, m, "ctrl+c")
	if m.recovery == nil || m.quitting {
		t.Fatal("one ctrl+c on the view quits")
	}
}
