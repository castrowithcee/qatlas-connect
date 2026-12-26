package tui

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// Rebinding a key on the General form and saving writes the same tui.yaml for the files of earlier versions
// and of this one, and a restart reads back what was saved.
func TestRebindingAKeyWritesTheSameFileForEveryVersion(t *testing.T) {
	keepKeys(t)
	t.Cleanup(func() { setLanguage(kitprefs.LanguageEnglish) })
	for _, tc := range []struct{ name, file, want string }{
		{"v2.0.0", "theme: dark\nstart: library\nicons: none\nlanguage: english\nmouse: true\n",
			"theme: qatlas dark\nstart: library\nicons: unicode\nlanguage: english\nmouse: true\nnavigation: tabs\nkeys:\n  help: f6\nformat: 2\n"},
		{"v2.2.0", "theme: qatlas dark\nstart: overview\nicons: nerdfont\nlanguage: deutsch\nmouse: false\nformat: 2\n" +
			"keys:\n  info: f3\n  save: f7\n",
			"theme: qatlas dark\nstart: overview\nicons: nerdfont\nlanguage: deutsch\nmouse: false\nnavigation: tabs\n" +
				"keys:\n  help: f6\n  info: f3\n  save: f7\nformat: 2\n"},
		{"current", "",
			"theme: terminal\nstart: overview\nicons: unicode\nlanguage: english\nmouse: true\nnavigation: tabs\nkeys:\n  help: f6\nformat: 2\n"},
	} {
		m, path := lockedVaultModel(t)
		if tc.file != "" {
			mustNoError(t, os.WriteFile(path, []byte(tc.file), 0o600))
			m.prefs, _ = kitprefs.LoadWarnings(path, PrefsSchema())
		} else {
			_, err := m.savePrefs(m.prefs, m.prefs)
			mustNoError(t, err)
		}
		applyKeys(m.prefs.Keys)
		setLanguage(kitprefs.LanguageEnglish)
		openSectionByName(t, m, sectionGeneral)
		bindKey(t, m, "help key", "f6")
		if m.fail != "" {
			t.Fatalf("%s: the key was refused: %s", tc.name, m.fail)
		}
		pump(t, m, firstKey(t, actSave))
		data, err := os.ReadFile(path)
		mustNoError(t, err)
		if string(data) != tc.want {
			t.Errorf("%s: tui.yaml =\n%q\nwant\n%q (status %q fail %q)", tc.name, data, tc.want, m.said(), m.fail)
		}
		again, warnings := kitprefs.LoadWarnings(path, PrefsSchema())
		if !reflect.DeepEqual(again, m.prefs) || len(warnings) != 0 || again.Keys[actHelp] != "f6" {
			t.Errorf("%s: a restart reads %+v %v, saved %+v", tc.name, again, warnings, m.prefs)
		}
		applyKeys(nil)
	}
}

// kitSettingsScreens are the settings forms for the key line and click tests beyond the pages the sections
// already open: the General form on a key row, the vault form with an action row and the Defaults form.
func kitSettingsScreens() []struct {
	name  string
	build func(t *testing.T) *Model
} {
	return []struct {
		name  string
		build func(t *testing.T) *Model
	}{
		{"general form on a key row", func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionGeneral)
			focusKeyRow(t, m, "save key")
			return m
		}},
		{"vault form with an action", func(t *testing.T) *Model {
			// An unencrypted vault offers to encrypt it and needs no passphrase to build.
			m := sizedModel(unencryptedVaultModel(t), 140, 40)
			openVaultSection(t, m)
			return m
		}},
		{"defaults form", func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionDefaults)
			pressNew(t, m)
			return m
		}},
	}
}

// Every settings form with a row that takes input runs on the kit's form; a page of action rows has only the
// back button.
func TestSettingsFormsRunOnTheKitForm(t *testing.T) {
	for _, s := range []section{sectionGeneral, sectionVault, sectionTransfer, sectionUpdate, sectionSelftest, sectionDefaults} {
		m := sizedModel(groupModel(t), 140, 40)
		if s == sectionVault {
			// A vault form needs a row that takes input, such as the action to encrypt.
			m = sizedModel(unencryptedVaultModel(t), 140, 40)
		}
		openSectionByName(t, m, s)
		if s == sectionDefaults {
			pressNew(t, m)
		}
		plain := ansi.Strip(m.render())
		if m.kf == nil || m.screen != screenForm {
			t.Fatalf("%s: the form does not run on the kit form", s.key())
		}
		// The form of a new entry shows its save bar from the start, a page of settings once something changed.
		if save := strings.Contains(plain, " F2 save "); save != (s == sectionDefaults) || !strings.Contains(plain, "esc ") {
			t.Errorf("%s: the buttons or the way out do not fit the page:\n%s", s.key(), plain)
		}
		if s == sectionGeneral {
			stepChoice(t, m, 1)
			if plain = ansi.Strip(m.render()); !strings.Contains(plain, " F2 save ") || !strings.Contains(plain, " esc discard ") {
				t.Errorf("a changed page shows no save bar:\n%s", plain)
			}
		}
	}
}

// The preview of a page draws no focus, and a click on it only moves the focus into the form, to the row it
// hit: a choice opens no list and an action row starts nothing.
func TestAPagePreviewDrawsNoFocusAndAClickOnlyFocuses(t *testing.T) {
	for _, c := range []struct {
		page  section
		label string
	}{{sectionGeneral, langLabel}, {sectionTransfer, "export"}} {
		m, _ := lockedVaultModel(t)
		previewPage(t, m, c.page)
		if plain := ansi.Strip(m.render()); strings.Contains(plain, "> "+labelText(m.fields[m.focus].label)) {
			t.Errorf("%s: the preview draws the focus:\n%s", c.page.key(), plain)
		}
		clickOn(t, m, labelText(c.label))
		if m.screen != screenForm || m.fields[m.focus].label != c.label || m.kf.form.Open() || m.dirty() {
			t.Errorf("%s: a click on the preview: screen %v focus %q list open %v", c.page.key(), m.screen,
				m.fields[m.focus].label, m.kf.form.Open())
		}
	}
}

// A double click on a key row takes a key, as enter does, and a click only marks it; the key line and the status say
// so, and the mouse rests until the key is taken.
func TestAKeyRowTakesAKeyWithADoubleClick(t *testing.T) {
	keepKeys(t)
	m, _ := lockedVaultModel(t)
	sizedModel(m, 140, 40)
	openSectionByName(t, m, sectionGeneral)
	clickTarget(t, m, formTarget(t, m, formFieldItem+"save key"))
	if m.keyCapture() || m.fields[m.focus].label != "save key" {
		t.Fatalf("the first click: capture %v focus %q", m.keyCapture(), m.fields[m.focus].label)
	}
	// The focused row moves where the form scrolls to it, so its target is read again.
	doubleClick(t, func() { clickTarget(t, m, formTarget(t, m, formFieldItem+"save key")) })
	if !m.keyCapture() || !strings.Contains(m.said(), "Press the new key") {
		t.Fatalf("the double click: capture %v status %q", m.keyCapture(), m.said())
	}
	press(t, m, "f7")
	if m.keyCapture() || m.fieldValue("save key") != "f7" || !strings.Contains(ansi.Strip(m.render()), "F7") {
		t.Errorf("the key after the click: capture %v value %q", m.keyCapture(), m.fieldValue("save key"))
	}
}

// A click on a vault action asks every question its key asks before anything is written, and the passphrases
// typed there reach no view, message, comparison of the form or file beside the vault, a wrong one included.
func TestVaultActionClicksAskFirstAndLeakNoPassphrase(t *testing.T) {
	const passphrase, wrong = "canary-pass-6d2e", "canary-wrong-81fb"
	m := unencryptedVaultModel(t)
	sizedModel(m, 140, 40)
	openVaultSection(t, m)
	var seen strings.Builder
	keep := func() {
		seen.WriteString(m.render() + m.said() + m.fail + m.busy + m.formState())
		if m.kf != nil {
			seen.WriteString(m.kitFormState())
		}
	}
	clickTarget(t, m, formTarget(t, m, formFieldItem+"encrypt"))
	if m.screen != screenVaultOffer || m.vaultState() != vault.StateUnencrypted {
		t.Fatalf("the click on encrypt: screen %v state %v, want the passphrase asked first", m.screen, m.vaultState())
	}
	for range 2 {
		typeText(t, m, passphrase)
		keep()
		pump(t, m, "enter")
		keep()
	}
	key := keepRecoveryKey(t, m)
	if m.fail != "" || m.vaultState() == vault.StateUnencrypted || m.screen != screenForm {
		t.Fatalf("encrypting: fail %q state %v screen %v", m.fail, m.vaultState(), m.screen)
	}
	clickTarget(t, m, formTarget(t, m, formFieldItem+"change passphrase"))
	if m.screen != screenVaultOffer {
		t.Fatalf("the click on change passphrase: screen %v, want the current passphrase asked", m.screen)
	}
	typeText(t, m, wrong)
	pump(t, m, "enter")
	keep()
	if !strings.Contains(m.fail, "wrong passphrase") {
		t.Fatalf("a wrong passphrase: fail %q", m.fail)
	}
	pump(t, m, "esc")
	keep()
	dir := filepath.Dir(m.store.Path())
	mustNoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		// A key that was not shown is empty, which every file contains.
		if strings.Contains(string(data), key) {
			t.Errorf("the recovery key was not shown, or stands in %s", filepath.Base(path))
		}
		seen.Write(data)
		return err
	}))
	for _, canary := range []string{passphrase, wrong} {
		if strings.Contains(seen.String(), canary) {
			t.Errorf("the passphrase %q left the vault's prompt", canary)
		}
	}
}

// Saving the vault settings with a click on the save button asks for the admin session first, as F2 does.
func TestVaultSettingsSaveButtonNeedsTheAdminSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "qconnect")
	mustNoError(t, newTestStore(t, filepath.Join(dir, "config.yaml")).Save(newTestConfig(t)))
	m, _ := newEncryptedVaultModel(t, dir, "hunter2", true)
	sizedModel(m, 140, 40)
	openVaultSection(t, m)
	focusRole(t, m, "log retention")
	clearField(t, m)
	typeText(t, m, "30")
	clickTarget(t, m, formButton(t, m, actSave))
	if m.screen != screenAdminAuth {
		t.Fatalf("the save button without an admin session = screen %v, want the admin dialog", m.screen)
	}
	if _, err := os.Stat(filepath.Join(dir, vault.DirName, "settings.age")); !os.IsNotExist(err) {
		t.Fatalf("settings.age exists before the passphrase: %v", err)
	}
}
