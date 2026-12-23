package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// storageWords are the words that name each place for secrets in a hint, in both languages.
var storageWords = map[string][]string{
	storageKeyring: {"keyring", "Schlüsselbund"},
	storageVault:   {"vault", "Tresor"},
	storageEnv:     {"environment variables", "Umgebungsvariablen"},
}

// The line under the storage row names the place the row stands on and no other, on every form that has the
// row and after every change of the choice.
func TestStorageHintFollowsTheChoice(t *testing.T) {
	forms := map[string]struct {
		open    func(t *testing.T, m *Model)
		choices []string
	}{
		"credential": {func(t *testing.T, m *Model) {
			openSectionByName(t, m, sectionCredentials)
			pressNew(t, m)
		}, []string{storageVault, storageEnv, storageVault, storageKeyring}},
		"setup": {func(t *testing.T, m *Model) { walkSetup(t, m, stepCredential) },
			[]string{storageVault, storageEnv, storageVault, storageKeyring}},
		"payload": {func(t *testing.T, m *Model) {
			openSectionByName(t, m, sectionCredentials)
			m.openPayloadNew()
		}, []string{storageVault, storageKeyring}},
	}
	for name, form := range forms {
		eachPlatform(t, name, func(t *testing.T) {
			eachLanguage(t, func(t *testing.T) {
				m, _, _, _, _ := newStoreModel(t)
				m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
				form.open(t, m)
				focusField(t, m, storageLabel)
				assertStorageHint(t, m, storageKeyring)
				for _, choice := range form.choices {
					selectChoice(t, m, choice)
					assertStorageHint(t, m, choice)
				}
			})
		})
	}
}

// eachPlatform runs body once per supported system, whose keyrings have names of different length.
func eachPlatform(t *testing.T, name string, body func(t *testing.T)) {
	t.Helper()
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(name+"/"+goos, func(t *testing.T) {
			old := platform
			platform = goos
			t.Cleanup(func() { platform = old })
			body(t)
		})
	}
}

func assertStorageHint(t *testing.T, m *Model, choice string) {
	t.Helper()
	hint := m.fieldHint(*m.field(storageLabel))
	for place, words := range storageWords {
		named := slices.ContainsFunc(words, func(word string) bool { return strings.Contains(hint, word) })
		if named != (place == choice) {
			t.Errorf("under %q the hint %q names %q: %t", choice, hint, place, named)
		}
	}
	if view := stripSGR(m.render()); !strings.Contains(view, hint) {
		t.Errorf("under %q the form does not show the hint %q on one line:\n%s", choice, hint, view)
	}
}
