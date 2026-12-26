package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// The Overview names the digits that open an area once, in every language.
func TestOverviewFooterNamesTheAreaKeysOnce(t *testing.T) {
	m := overviewModel(t, mustModel(t))
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		useLanguage(t, lang)
		if line := m.footerKeys(m.overviewKeys()); strings.Count(line, keyLabel(actArea)) != 1 {
			t.Errorf("%s: the footer does not name %q once: %q", lang, keyLabel(actArea), line)
		}
	}
}

// footerKeys is the footer text of a screen as drawn: the info placeholder names the key that reaches the
// explanation of the focused row.
func (m *Model) footerKeys(text string) string {
	return footerResolve(translator(infoExtraLabel() != "" && !m.infoReachable()), text)
}
