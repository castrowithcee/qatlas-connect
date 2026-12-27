package tui

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/uiprefs"
	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// twoGeneralWindows are two editors started on the same preferences file, each on its General form.
func twoGeneralWindows(t *testing.T) (first, second *Model, path string) {
	t.Helper()
	keepKeys(t)
	useLanguage(t, i18n.English)
	useColour(t)
	first, path = lockedVaultModel(t)
	mustNoError(t, os.WriteFile(path, []byte("theme: terminal\neditor: vim\nfooter: 1\nkeys:\n  keys: f3\n"), 0o600))
	second, _ = lockedVaultModel(t)
	for _, m := range []*Model{first, second} {
		m.prefs, _ = kitprefs.LoadWarnings(path, PrefsSchema())
		m.savePrefs = savePrefsTo(path)
		openSectionByName(t, m, sectionGeneral)
	}
	return first, second, path
}

// setGeneral chooses value in the row label of the General form.
func setGeneral(t *testing.T, m *Model, label, value string) {
	t.Helper()
	focusKeyRow(t, m, label)
	for i, choice := range m.fields[m.focus].choices {
		if choice == value {
			m.fields[m.focus].index = i
			return
		}
	}
	t.Fatalf("%s offers no %q", label, value)
}

func bindGeneral(t *testing.T, m *Model, label, key string) {
	t.Helper()
	focusKeyRow(t, m, label)
	m.fields[m.focus].bound = key
}

// Each window saves what was changed in it: the settings of the other one, and those without a row, stay.
func TestTwoWindowsKeepEachOthersSettings(t *testing.T) {
	first, second, path := twoGeneralWindows(t)
	setGeneral(t, first, themeLabel, uiprefs.ThemeQatlasLight)
	setGeneral(t, first, mouseLabel, uiprefs.ChoiceMouseOff)
	bindGeneral(t, first, "help key", "f13")
	first.saveGeneral(false)
	setGeneral(t, second, langLabel, kitprefs.LanguageGerman)
	bindGeneral(t, second, "lock key", "f7")
	second.saveGeneral(false)
	if first.fail != "" || second.fail != "" {
		t.Fatalf("saving reported %q and %q", first.fail, second.fail)
	}

	want := kitprefs.Prefs{Theme: uiprefs.ThemeQatlasLight, Start: uiprefs.DefaultStart, Icons: kitprefs.IconsUnicode,
		Language: kitprefs.LanguageGerman, Navigation: kitprefs.NavigationTabs, Editor: "vim", FooterRows: 1,
		Keys: map[action]string{actHelp: "f13", actLock: "f7", kittui.ActionActions: "f3"}}
	storedPrefs(t, path, want)
	// The second window goes on from what the file holds, and taking the key of the first back works from there.
	if !reflect.DeepEqual(second.prefs, want) {
		t.Errorf("the second window holds %+v, want the stored settings", second.prefs)
	}
	bindGeneral(t, second, "help key", standardKey(actHelp))
	second.saveGeneral(false)
	delete(want.Keys, actHelp)
	storedPrefs(t, path, want)
}

func storedPrefs(t *testing.T, path string, want kitprefs.Prefs) {
	t.Helper()
	if got, warnings := kitprefs.Load(path, PrefsSchema()); len(warnings) != 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("stored = %+v %v, want %+v", got, warnings, want)
	}
}

// Without a file, or with one that is damaged, a save writes the settings of the window.
func TestASaveWithoutAUsableFileWritesTheWindow(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"missing": os.Remove,
		"damaged": func(path string) error { return os.WriteFile(path, []byte("theme: [\n"), 0o600) },
	} {
		first, _, path := twoGeneralWindows(t)
		setGeneral(t, first, themeLabel, uiprefs.ThemeQatlasLight)
		first.saveGeneral(false)
		mustNoError(t, damage(path))
		setGeneral(t, first, langLabel, kitprefs.LanguageGerman)
		first.saveGeneral(false)
		got, warnings := kitprefs.Load(path, PrefsSchema())
		if first.fail != "" || len(warnings) != 0 || got.Theme != uiprefs.ThemeQatlasLight ||
			got.Language != kitprefs.LanguageGerman || got.Editor != "vim" {
			t.Errorf("%s: stored = %+v %v (fail %q), want the settings of the window", name, got, warnings, first.fail)
		}
	}
}

// A key the other window gave to another action meanwhile is refused as in the form, and nothing is saved.
func TestAKeyTakenInTheOtherWindowIsRefused(t *testing.T) {
	first, second, path := twoGeneralWindows(t)
	bindGeneral(t, first, "help key", "f13")
	first.saveGeneral(false)
	before, err := os.ReadFile(path)
	mustNoError(t, err)
	setGeneral(t, second, langLabel, kitprefs.LanguageGerman)
	bindGeneral(t, second, "lock key", "f13")
	second.saveGeneral(false)
	if !strings.Contains(second.fail, "f13: already the key of") {
		t.Errorf("fail = %q, want the key named as taken", second.fail)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("the refused save changed the file:\n%s", after)
	}
}
