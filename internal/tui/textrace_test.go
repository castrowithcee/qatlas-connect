package tui

import (
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// Background commands make texts while the event loop changes the language and the keys. Only the race detector
// (GOFLAGS=-race) fails on an unguarded access for sure.
func TestTextsAreMadeWhileTheLanguageChanges(t *testing.T) {
	useLanguage(t, i18n.English)
	t.Cleanup(func() { applyKeys(nil) })
	want := map[string]bool{}
	for _, lang := range []string{kitprefs.LanguageGerman, kitprefs.LanguageEnglish} {
		setLanguage(lang)
		want[tr(tLogLocked)] = true
	}
	var makers sync.WaitGroup
	for range 4 {
		makers.Go(func() {
			for range 50 {
				if got := tr(tLogLocked); !want[got] {
					t.Errorf("text = %q, want it in one of the languages", got)
				}
				footerKeys("{down} open · {quit} quit")
				kindText("service")
				keyLabel(actEnter)
			}
		})
	}
	for range 10 {
		setLanguage(kitprefs.LanguageGerman)
		applyKeys(map[action]string{actQuit: "Z"})
		setLanguage(kitprefs.LanguageEnglish)
		applyKeys(nil)
	}
	makers.Wait()
}
