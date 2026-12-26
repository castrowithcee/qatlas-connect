package tui

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// lostModel is an editor over an encrypted vault with the approved credential "reader" and no recovery key.
func lostModel(t *testing.T, unlocked bool) (m *Model, dir string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "qconnect")
	store, _, v := newApprovalFixture(t, dir, forgottenOld)
	mustNoError(t, v.SetSettings(vault.DefaultSettings()))
	m = openApprovalModel(t, store, dir)
	if unlocked {
		_, err := m.secrets.Vault().Unlock(forgottenOld)
		mustNoError(t, err)
	}
	return sizedModel(m, 100, 40), dir
}

// filesIn are the contents of every file below dir but the lock files, which any look at the vault may make.
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	mustNoError(t, filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(path, ".lock") {
			return err
		}
		data, err := os.ReadFile(path)
		files[strings.TrimPrefix(path, dir)] = string(data)
		return err
	}))
	return files
}

func plainCopyIn(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	mustNoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	mustNoError(t, os.WriteFile(path, []byte("synthetic"), 0o600))
	return path
}

// moveInto leaves the vault below dir as starting over does when it is cut short after it moved names.
func moveInto(t *testing.T, dir string, names ...string) {
	t.Helper()
	at := vault.New(dir).Dir()
	part := filepath.Join(at, ".earlier.part")
	mustNoError(t, os.MkdirAll(part, 0o700))
	for _, name := range names {
		mustNoError(t, os.Rename(filepath.Join(at, name), filepath.Join(part, name)))
	}
}

func wantStep(t *testing.T, m *Model, step startOverStep) {
	t.Helper()
	if m.startOver == nil {
		t.Fatalf("starting over is not open: error %q, status %q\n%s", m.fail, m.said(), ansi.Strip(m.render()))
	}
	if m.startOver.step != step {
		t.Fatalf("step %v, want %v: error %q %q", m.startOver.step, step, m.fail, m.startOver.problem)
	}
}

func wantShown(t *testing.T, m *Model, texts ...string) {
	t.Helper()
	q, _ := m.currentAsk()
	all := q.question + q.consequence
	for _, line := range q.details {
		all += line.Text
	}
	for _, text := range texts {
		if !strings.Contains(glued(all), glued(text)) {
			t.Errorf("the dialog does not say %q:\n%s", text, all)
		}
	}
}

// goOn answers a message with enter after the quiet moment it wants.
func goOn(t *testing.T, m *Model) {
	t.Helper()
	at := m.timeNow().Add(time.Second)
	m.now = func() time.Time { return at }
	pump(t, m, "enter")
}

// openFolder fails unless folder holds the vault that forgottenOld opens, with its secret.
func openFolder(t *testing.T, folder string) {
	t.Helper()
	old := t.TempDir()
	mustNoError(t, os.Rename(folder, filepath.Join(old, vault.DirName)))
	_, found, _, err := vault.New(old).Get("reader", "token-id", func(string) (string, error) { return forgottenOld, nil })
	if err != nil || !found {
		t.Errorf("the old vault in the folder: found %v, %v", found, err)
	}
}

// assertNewVaultInUse fails unless the vault below dir is the new one, which this window holds open, and key its
// recovery key.
func assertNewVaultInUse(t *testing.T, m *Model, dir, key string) {
	t.Helper()
	if !m.adminSessionActive() || m.vaultState() != vault.StateUnlocked || m.vaultKeySince.IsZero() {
		t.Error("the new passphrase does not count in this window")
	}
	if passphraseOpens(dir, forgottenOld) || !passphraseOpens(dir, forgottenNew) || !resets(t, dir, key) {
		t.Error("the new vault does not open with the new passphrase and its key")
	}
}

// Every prompt for the passphrase and the row of the Vault page lead to an empty vault, also a locked one and without
// an admin session. What was started does not run, and the recovery key comes once the message is answered.
func TestStartOverFromEveryPromptAndTheVaultPage(t *testing.T) {
	row := func(unlocked bool) forgottenPrompt {
		return forgottenPrompt{unlocked: unlocked, open: func(t *testing.T, m *Model, _ *int) {
			openVaultSection(t, m)
			focusRole(t, m, startOverLabel)
		}}
	}
	ways := map[string]forgottenPrompt{"row, locked": row(false), "row, unlocked": row(true)}
	for _, prompt := range forgottenPrompts()[:4] {
		ways[prompt.name] = prompt
	}
	for name, way := range ways {
		t.Run(name, func(t *testing.T) {
			m, dir := lostModel(t, way.unlocked)
			cfg, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
			mustNoError(t, err)
			ran := 0
			way.open(t, m, &ran)
			pump(t, m, map[bool]string{true: "enter", false: "tab"}[strings.HasPrefix(name, "row")])
			wantStep(t, m, startOverAsk)
			wantShown(t, m, tr(tStartOverLost), tr(tStartOverKept))
			pump(t, m, "y")
			enterText(t, m, forgottenNew, forgottenNew)

			wantStep(t, m, startOverDone)
			folders := vault.New(dir).EarlierVaults()
			if len(folders) != 1 {
				t.Fatalf("folders %v, want one", folders)
			}
			wantShown(t, m, folders[0], "reader", tr(tStartOverSecrets))
			if m.hasRecoveryKey() || m.recovery != nil {
				t.Error("the recovery key is made before the message was answered")
			}
			goOn(t, m)
			key := keepRecoveryKey(t, m)
			if key == "" {
				t.Fatal("no recovery key is shown")
			}
			if ran != 0 || m.adminAuth != nil || m.vaultUnlock != nil || m.vaultOffer != nil {
				t.Errorf("the prompt is still open or its action ran %d times", ran)
			}
			if now, _ := os.ReadFile(filepath.Join(dir, "config.yaml")); string(now) != string(cfg) {
				t.Error("the configuration changed")
			}
			assertNewVaultInUse(t, m, dir, key)
			openFolder(t, folders[0])
		})
	}
}

// The recovery key stays the first way where there is one, and the question leads back to it.
func TestStartOverComesAfterTheRecoveryKey(t *testing.T) {
	m, dir, _ := forgottenModel(t, false)
	before := filesIn(t, dir)
	press(t, m, "ctrl+l")
	pump(t, m, "tab")
	if m.reset == nil || m.startOver != nil {
		t.Fatal("the prompt does not ask for the recovery key first")
	}
	m.Update(tea.PasteMsg{Content: "typed"})
	pump(t, m, "tab")
	wantStep(t, m, startOverAsk)
	wantShown(t, m, tr(tStartOverTryKey))
	for _, back := range []string{"tab", "esc", "n", "enter"} {
		pump(t, m, back)
		if m.startOver != nil || m.reset == nil || m.reset.step != resetKey || typedInput(m) != "" {
			t.Fatalf("%s does not lead back to the recovery key", back)
		}
		pump(t, m, "tab")
	}
	pump(t, m, "n", "esc", "esc")

	openVaultSection(t, m)
	focusRole(t, m, startOverLabel)
	pump(t, m, "enter", "tab")
	if m.startOver != nil || m.reset == nil {
		t.Error("the question of the Vault page does not lead to the recovery key")
	}
	if !maps.Equal(filesIn(t, dir), before) {
		t.Error("a file changed")
	}
}

// Declining, an empty and two different passphrases, and leaving at any step change nothing and keep nothing typed.
func TestStartOverRefusedChangesNothing(t *testing.T) {
	m, dir := lostModel(t, false)
	before := filesIn(t, dir)
	press(t, m, "ctrl+l")
	for _, no := range []string{"n", "esc", "enter"} {
		pump(t, m, "tab", no)
		if m.startOver != nil || m.screen != screenVaultUnlock {
			t.Fatalf("%s starts over", no)
		}
	}
	pump(t, m, "tab", "y", "enter")
	if wantStep(t, m, startOverNew); m.fail != tr(tPassphraseEmpty) {
		t.Errorf("an empty passphrase: %q", m.fail)
	}
	enterText(t, m, forgottenNew, "synthetic-other")
	if wantStep(t, m, startOverNew); m.fail != tr(tPassphraseMismatch) || m.startOver.next != "" {
		t.Errorf("two different passphrases: %q", m.fail)
	}
	pump(t, m, "esc", "tab", "y")
	enterText(t, m, forgottenNew)
	pump(t, m, "esc")
	assertNothingTyped(t, m, forgottenNew)
	if m.startOver != nil || !maps.Equal(filesIn(t, dir), before) {
		t.Error("something changed")
	}
}

// A vault another window made since the question is not the one the person agreed to lose.
func TestStartOverStopsWhereTheVaultChangedMeanwhile(t *testing.T) {
	m, dir := lostModel(t, false)
	press(t, m, "ctrl+l")
	pump(t, m, "tab", "y")
	enterText(t, m, forgottenNew)
	_, err := vault.New(dir).StartOver("synthetic-other", func() error { return nil })
	mustNoError(t, err)
	before := filesIn(t, dir)
	enterText(t, m, forgottenNew)
	if m.startOver != nil || m.fail != tr(tStartOverChanged) || !maps.Equal(filesIn(t, dir), before) {
		t.Errorf("the new vault was set aside: error %q", m.fail)
	}
}

// The unencrypted copies are named and stay until the person answers, and making the recovery key deletes them.
func TestStartOverNamesTheUnencryptedCopiesBeforeTheyGo(t *testing.T) {
	m, dir := lostModel(t, false)
	copied := plainCopyIn(t, dir)
	press(t, m, "ctrl+l")
	pump(t, m, "tab", "y")
	enterText(t, m, forgottenNew, forgottenNew)
	wantStep(t, m, startOverDone)
	wantShown(t, m, copied, tr(tStartOverCopiesWhy))
	goOn(t, m)
	wantStep(t, m, startOverCopies)
	wantShown(t, m, copied, tr(tStartOverCopiesWhy))
	pump(t, m, "enter", "esc", "ctrl+c")
	pumpTick(m)
	if _, err := os.Stat(copied); err != nil || m.quitting || m.hasRecoveryKey() {
		t.Fatalf("the copy went before it was answered: %v", err)
	}
	if !strings.Contains(m.said(), tr(tQuitWaitStartOver)) {
		t.Errorf("ctrl+c says %q", m.said())
	}
	goOn(t, m)
	if keepRecoveryKey(t, m) == "" {
		t.Error("no recovery key is shown")
	}
	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("the copy: %v, want it gone with the recovery key", err)
	}
}

// A vault moved only in part leads from every prompt to the end of starting over, and one moved whole from the start.
func TestAnInterruptedStartOverIsFinished(t *testing.T) {
	finish := func(t *testing.T, m *Model, dir string) {
		t.Helper()
		wantStep(t, m, startOverAsk)
		wantShown(t, m, tr(tStartOverCutShort))
		pump(t, m, "y")
		enterText(t, m, forgottenNew, forgottenNew)
		wantStep(t, m, startOverDone)
		folders := vault.New(dir).EarlierVaults()
		if len(folders) != 1 {
			t.Fatalf("folders %v, want one", folders)
		}
		wantShown(t, m, folders[0])
		goOn(t, m)
		if keepRecoveryKey(t, m) == "" || !passphraseOpens(dir, forgottenNew) {
			t.Error("the new vault is not ready")
		}
		openFolder(t, folders[0])
	}
	for _, prompt := range forgottenPrompts()[:4] {
		t.Run(prompt.name, func(t *testing.T) {
			m, dir := lostModel(t, prompt.unlocked)
			moveInto(t, dir, "recipient")
			ran := 0
			prompt.open(t, m, &ran)
			finish(t, m, dir)
		})
	}
	t.Run("moved whole", func(t *testing.T) {
		_, dir := lostModel(t, false)
		moveInto(t, dir, "recipient", "secrets.age", "settings.age", "key.age")
		m := startFirst(t, dir)
		finish(t, m, dir)
	})
	t.Run("declined", func(t *testing.T) {
		m, dir := lostModel(t, false)
		moveInto(t, dir, "recipient")
		press(t, m, "ctrl+l")
		pump(t, m, "n")
		if m.screen != screenVaultUnlock || m.startOver != nil {
			t.Fatalf("screen %v, want the prompt", m.screen)
		}
		pump(t, m, "tab")
		finish(t, m, dir)
	})
}

// A recovery key left behind helps nothing once the vault is moved in part, so the way out is only the empty vault.
func TestAnInterruptedStartOverLeadsPastTheRecoveryKey(t *testing.T) {
	m, dir, _ := forgottenModel(t, false)
	moveInto(t, dir, "recipient")
	press(t, m, "ctrl+l")
	pump(t, m, "n", "tab")
	if m.reset != nil {
		t.Fatal("the prompt asks for a recovery key that cannot help")
	}
	wantStep(t, m, startOverAsk)
	if q, _ := m.currentAsk(); len(q.answers) != 3 || strings.Contains(q.details[len(q.details)-1].Text, tr(tStartOverTryKey)) {
		t.Error("the question offers the recovery key")
	}
}

// interruptedForm is an editor over the form of "reader", whose vault starting over moved whole, and the unencrypted
// copy left. The person has just typed the first secret of the next vault.
func interruptedForm(t *testing.T) (m *Model, dir, copied string) {
	t.Helper()
	m, dir = lostModel(t, false)
	copied = plainCopyIn(t, dir)
	moveInto(t, dir, "recipient", "secrets.age", "settings.age", "key.age")
	openSectionByName(t, m, sectionCredentials)
	m.openForm("reader")
	focusRole(t, m, "token-secret")
	pump(t, m, "enter")
	enterText(t, m, "synthetic-first")
	return m, dir, copied
}

// A first secret does not make the vault past an interrupted start over: that is finished first and tells what it has
// to, and then the secret goes into the new vault.
func TestAFirstSecretFinishesAnInterruptedStartOver(t *testing.T) {
	m, dir, copied := interruptedForm(t)
	wantStep(t, m, startOverAsk)
	wantShown(t, m, tr(tStartOverCutShort), tr(tStartOverThenStores))
	pump(t, m, "y")
	enterText(t, m, forgottenNew, forgottenNew)
	wantStep(t, m, startOverDone)
	folders := vault.New(dir).EarlierVaults()
	if len(folders) != 1 {
		t.Fatalf("folders %v, want one", folders)
	}
	wantShown(t, m, folders[0], copied, "reader")
	goOn(t, m)
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("the copy went before it was answered: %v", err)
	}
	goOn(t, m)
	keepRecoveryKey(t, m)
	if m.screen != screenForm || m.fail != "" || m.vaultBusy || m.writes != 0 || m.newVault != "" || m.vaultKeySince.IsZero() {
		t.Errorf("screen %v, error %q, busy %v %d", m.screen, m.fail, m.vaultBusy, m.writes)
	}
	next := vault.New(dir)
	value, found, _, err := next.Get("reader", "token-secret", func(string) (string, error) { return forgottenNew, nil })
	if err != nil || !found || value != "synthetic-first" {
		t.Errorf("the first secret in the new vault: found %v, %v", found, err)
	}
	openFolder(t, folders[0])
}

// Declined, at the question or a passphrase, no vault is made and the form is there again.
func TestAFirstSecretMakesNoVaultPastAnInterruptedStartOver(t *testing.T) {
	for name, leave := range map[string][]string{"no": {"n"}, "back": {"y", "esc"}} {
		t.Run(name, func(t *testing.T) {
			m, dir, copied := interruptedForm(t)
			pump(t, m, leave...)
			if m.startOver != nil || m.vaultOffer != nil || m.screen != screenForm || m.newVault != "" {
				t.Errorf("screen %v, prompt %v, want the form", m.screen, m.vaultOffer != nil)
			}
			if _, err := os.Stat(copied); err != nil || !m.startOverInterrupted() || vaultStateIn(t, dir) != vault.StateAbsent {
				t.Errorf("a vault was made or the copy is gone: %v", err)
			}
		})
	}
	t.Run("another write runs", func(t *testing.T) {
		m, dir := lostModel(t, false)
		moveInto(t, dir, "recipient", "secrets.age", "settings.age", "key.age")
		m.writes = 1
		cancelled := false
		m.openNewVaultOffer(func(func(string) (string, error)) tea.Cmd { t.Error("resumed"); return nil },
			func() tea.Cmd { cancelled = true; return nil })
		if !cancelled || m.vaultOffer != nil || m.startOver != nil {
			t.Error("the caller is left waiting")
		}
	})
}

// A failure leaves the vault, tells why and ends the admin session, and the prompt is there again.
func TestAFailedStartOverKeepsTheVault(t *testing.T) {
	m, dir := lostModel(t, true)
	proof, err := manage.VerifyPassphrase(m.secrets.Vault(), forgottenOld)
	mustNoError(t, err)
	m.startAdminSession(proof)
	mustNoError(t, os.WriteFile(filepath.Join(vault.New(dir).Dir(), ".earlier.part"), nil, 0o600))
	openVaultSection(t, m)
	focusRole(t, m, startOverLabel)
	pump(t, m, "enter", "y")
	enterText(t, m, forgottenNew, forgottenNew)
	wantStep(t, m, startOverFailed)
	wantShown(t, m, ".earlier.part")
	if m.adminSessionActive() || m.startOver.next != "" {
		t.Error("the admin session or the new passphrase is still there")
	}
	goOn(t, m)
	if m.startOver != nil || m.recovery != nil || m.screen != screenForm || !passphraseOpens(dir, forgottenOld) {
		t.Error("the vault is not as before")
	}
}

// Changes nobody saved are named before and after: a form stays open with them, those of the vault settings go.
func TestStartOverTellsWhatBecomesOfUnsavedChanges(t *testing.T) {
	m, dir := lostModel(t, true)
	openSectionByName(t, m, sectionConnections)
	m.openForm("personal")
	focusRole(t, m, "description")
	typeText(t, m, "still typed")
	forgottenPrompts()[2].open(t, m, new(int))
	pump(t, m, "tab")
	wantShown(t, m, tr(tStartOverUnsaved))
	pump(t, m, "y")
	enterText(t, m, forgottenNew, forgottenNew)
	goOn(t, m)
	keepRecoveryKey(t, m)
	if m.screen != screenForm || m.fieldValue("description") != "still typed" || !m.dirty() {
		t.Errorf("screen %v, want the form with what was typed", m.screen)
	}
	if !strings.Contains(m.warning, tr(tStartOverStillOpen)) {
		t.Errorf("status %q", m.said())
	}
	cfg, err := newTestStore(t, filepath.Join(dir, "config.yaml")).Load()
	mustNoError(t, err)
	if cfg.Connections["personal"].Description != "" {
		t.Error("the change was saved")
	}

	m, _ = lostModel(t, true)
	openVaultSection(t, m)
	focusRole(t, m, logRetentionLabel)
	typeText(t, m, "1")
	focusRole(t, m, startOverLabel)
	pump(t, m, "enter")
	wantShown(t, m, tr(tStartOverDropped))
	pump(t, m, "y")
	enterText(t, m, forgottenNew, forgottenNew)
	goOn(t, m)
	keepRecoveryKey(t, m)
	if m.dirty() || m.settingsShown == nil || *m.settingsShown != vault.DefaultSettings() {
		t.Error("the page does not show the settings of the new vault")
	}
}

// A path and a name are data: no control character of theirs reaches the terminal.
func TestWhatStartOverTellsIsSafeToPrint(t *testing.T) {
	m, _ := lostModel(t, false)
	bad := "a\x1b]0;b\x07\u202ec"
	for _, step := range []startOverStep{startOverDone, startOverCopies} {
		m.startOver = &vaultStartOver{step: step, done: manage.StartedOver{Folders: []string{bad}, Credentials: []string{bad},
			PlainCopies: []string{bad}, Warning: bad}}
		q, _ := m.currentAsk()
		for _, line := range q.details {
			noControl(t, "a line", line.Text)
			if strings.ContainsRune(line.Text, '\u202e') {
				t.Error("a line holds an invisible character")
			}
		}
	}
}

// Every view fits the smallest terminal with its answers, in both languages.
func TestStartOverFitsTheSmallestTerminal(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, dir, _ := forgottenModel(t, false)
		plainCopyIn(t, dir)
		sizedModel(m, minimumWidth, minimumHeight)
		shows := func(labels ...string) {
			t.Helper()
			m.syncQuestion()
			view := m.render()
			assertViewFits(t, view, minimumWidth, minimumHeight)
			for _, label := range labels {
				if !strings.Contains(glued(screenText(m)), glued(tr(hintLabelID(label)))) {
					t.Errorf("the view does not show %q:\n%s", tr(hintLabelID(label)), ansi.Strip(view))
				}
			}
		}
		press(t, m, "ctrl+l")
		pump(t, m, "tab")
		shows("{next} key lost", "{back} to the passphrase")
		pump(t, m, "tab")
		shows("{yes} start over", "{next} have the key", "{no}/{back} cancel")
		m.startOver.interrupted = true
		shows("{yes} start over")
		pump(t, m, "y")
		shows("{enter} ok", "{back} cancel")
		enterText(t, m, forgottenNew, forgottenNew)
		wantStep(t, m, startOverDone)
		shows("{enter} continue")
		m.startOver.done.PlainCopies = slices.Repeat([]string{"/first/copy.bak"}, 30)
		m.startOver.done.Credentials = slices.Repeat([]string{"a-credential"}, 30)
		// The copies stand first, so many lines push neither them nor the answer off the screen.
		shows("{enter} continue")
		for _, text := range []string{tr(tStartOverCopiesNote), "/first/copy.bak"} {
			if !strings.Contains(glued(screenText(m)), glued(text)) {
				t.Errorf("the first message does not show %q:\n%s", text, ansi.Strip(m.render()))
			}
		}
		goOn(t, m)
		shows("{enter} delete copies")
	})
}
