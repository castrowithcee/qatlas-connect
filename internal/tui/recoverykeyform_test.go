package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func vaultRow(m *Model, label string) (field, bool) {
	for _, f := range m.fields {
		if f.label == label {
			return f, true
		}
	}
	return field{}, false
}

// assertRecoveryRows checks the rows of the Vault page: the state and exactly the actions that apply to it.
func assertRecoveryRows(t *testing.T, m *Model, has bool) {
	t.Helper()
	state, _ := vaultRow(m, recoveryKeyLabel)
	want := tr(tRecoveryStateNone)
	if has {
		want = tr(tRecoveryStatePresent)
	}
	if state.text != want || !state.readOnly {
		t.Errorf("the page shows the recovery key as %q, want %q", state.text, want)
	}
	for label, offered := range map[string]bool{makeRecoveryKeyLabel: !has, replaceRecoveryKeyLabel: has, removeRecoveryKeyLabel: has} {
		if _, ok := vaultRow(m, label); ok != offered {
			t.Errorf("the page offers %q: %v, want %v", label, ok, offered)
		}
	}
}

// adminVaultPage opens the Vault page of an editor with an open admin session.
func adminVaultPage(t *testing.T, dir string) *Model {
	t.Helper()
	m, _ := newEncryptedVaultModel(t, dir, forgottenOld, true)
	sizedModel(m, 100, 40)
	openVaultSection(t, m)
	proof, err := manage.VerifyPassphrase(m.secrets.Vault(), forgottenOld)
	mustNoError(t, err)
	m.startAdminSession(proof)
	return m
}

// startRecoveryRow presses enter on a row, which asks for the passphrase and names the consequence first, whatever
// admin session is open.
func startRecoveryRow(t *testing.T, m *Model, label string, consequence textID) {
	t.Helper()
	focusRole(t, m, label)
	press(t, m, "enter")
	if m.screen != screenVaultOffer || !strings.Contains(glued(screenText(m)), glued(tr(consequence))) {
		t.Fatalf("%q does not ask for the passphrase and name what follows: screen %v\n%s", label, m.screen, ansi.Strip(m.render()))
	}
}

func TestTheVaultPageManagesTheRecoveryKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := adminVaultPage(t, dir)
	assertRecoveryRows(t, m, false)

	startRecoveryRow(t, m, makeRecoveryKeyLabel, tRecoveryMakeAsk)
	enterText(t, m, "wrong")
	if m.fail != tr(tPassphraseWrong) || m.screen != screenVaultOffer || m.hasRecoveryKey() {
		t.Fatalf("a wrong passphrase: error %q, screen %v", m.fail, m.screen)
	}
	pump(t, m, "esc")
	if m.hasRecoveryKey() {
		t.Fatal("esc made a key")
	}
	startRecoveryRow(t, m, makeRecoveryKeyLabel, tRecoveryMakeAsk)
	enterText(t, m, forgottenOld)
	first := keepRecoveryKey(t, m)
	assertRecoveryRows(t, m, true)

	startRecoveryRow(t, m, replaceRecoveryKeyLabel, tRecoveryReplaceAsk)
	enterText(t, m, forgottenOld)
	second := keepRecoveryKey(t, m)
	assertRecoveryRows(t, m, true)
	if first == "" || second == "" || first == second {
		t.Fatal("replacing shows no new key")
	}
	if resets(t, dir, first) {
		t.Error("the replaced key still sets a passphrase")
	}
	if !passphraseOpens(dir, forgottenOld) {
		t.Fatal("the passphrase changed")
	}

	startRecoveryRow(t, m, removeRecoveryKeyLabel, tRecoveryRemoveAsk)
	enterText(t, m, forgottenOld)
	if m.fail != "" || !strings.Contains(m.said(), tr(tRecoveryRemoved)) {
		t.Errorf("removing: error %q, status %q", m.fail, m.said())
	}
	assertRecoveryRows(t, m, false)
	if resets(t, dir, second) {
		t.Error("the removed key still sets a passphrase")
	}
}

// A key made or removed by another process since the page was drawn stops the action: its question would name the wrong
// consequence.
func TestARecoveryKeyChangedElsewhereStopsTheAction(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m := adminVaultPage(t, dir)
	other := vault.New(dir)
	key, err := other.NewRecoveryKey(forgottenOld)
	mustNoError(t, err)
	focusRole(t, m, makeRecoveryKeyLabel)
	press(t, m, "enter")
	if m.screen != screenForm || m.said() != tr(tRecoveryChangedElsewhere) {
		t.Fatalf("a key made elsewhere: screen %v, status %q", m.screen, m.said())
	}
	assertRecoveryRows(t, m, true)

	startRecoveryRow(t, m, replaceRecoveryKeyLabel, tRecoveryReplaceAsk)
	mustNoError(t, other.RemoveRecoveryKey(forgottenOld))
	enterText(t, m, forgottenOld)
	if m.recovery != nil || m.hasRecoveryKey() || m.said() != tr(tRecoveryChangedElsewhere) {
		t.Fatalf("a key removed while the passphrase was typed: made %v, status %q", m.recovery != nil, m.said())
	}
	assertRecoveryRows(t, m, false)
	if resets(t, dir, key) {
		t.Error("the removed key sets a passphrase")
	}
}

// A key that could not be replaced is not reported as missing.
func TestAFailedReplacementNamesTheEarlierKey(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, _, _ := forgottenModel(t, true)
		sizedModel(m, minimumWidth, minimumHeight)
		deliver(m, m.makeRecoveryKey("wrong", nil, nil))
		if m.recovery == nil || !m.recovery.earlier || !strings.Contains(glued(screenText(m)), glued(tr(tRecoveryNotReplaced))) {
			t.Errorf("the view does not name the failed replacement:\n%s", ansi.Strip(m.render()))
		}
		assertViewFits(t, m.render(), minimumWidth, minimumHeight)
		at := m.timeNow().Add(time.Second)
		m.now = func() time.Time { return at }
		pump(t, m, "enter")
		if m.recovery != nil || !m.hasRecoveryKey() {
			t.Error("the answer does not go on with the earlier key")
		}
	})
}

// Over a locked vault the actions work as well and leave it open in this window, as its passphrase does anywhere.
func TestALockedVaultGetsARecoveryKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	m, _ := newEncryptedVaultModel(t, dir, forgottenOld, false)
	openVaultSection(t, m)
	startRecoveryRow(t, m, makeRecoveryKeyLabel, tRecoveryMakeAsk)
	enterText(t, m, forgottenOld)
	key := keepRecoveryKey(t, m)
	if m.settingsShown == nil || !m.adminSessionActive() || m.vaultKeySince.IsZero() {
		t.Error("the page does not follow the vault that is open now")
	}
	if !resets(t, dir, key) {
		t.Error("the shown key does not set a new passphrase")
	}
}

// The rows and the prompts fit the smallest terminal in both languages, with what follows in full.
func TestTheRecoveryKeyRowsFitTheSmallestTerminal(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		m, _, _ := forgottenModel(t, true)
		openVaultSection(t, m)
		sizedModel(m, minimumWidth, minimumHeight)
		for label, consequence := range map[string]textID{replaceRecoveryKeyLabel: tRecoveryReplaceAsk, removeRecoveryKeyLabel: tRecoveryRemoveAsk} {
			focusRole(t, m, label)
			view := m.render()
			assertViewFits(t, view, minimumWidth, minimumHeight)
			for _, word := range strings.Fields(labelText(label)) {
				if !strings.Contains(ansi.Strip(view), word) {
					t.Errorf("the row %q is not readable:\n%s", labelText(label), ansi.Strip(view))
				}
			}
			startRecoveryRow(t, m, label, consequence)
			assertViewFits(t, m.render(), minimumWidth, minimumHeight)
			if !strings.Contains(ansi.Strip(m.render()), tr(hintLabelID("{next} forgotten"))) {
				t.Errorf("the prompt does not show the way over the recovery key:\n%s", ansi.Strip(m.render()))
			}
			pump(t, m, "esc")
		}
	})
}
