package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The save bar stands only while something changed, the focused row names the last saved value, and both start
// over from what was saved.
func TestTheSaveBarFollowsTheLastSavedRows(t *testing.T) {
	m, path := timedModel(t, config.Connection{Description: "before"})
	sizedModel(m, 140, 40)
	openEntryForm(t, m, sectionConnections, "wiki")
	view := func() string { return ansi.Strip(m.render()) }
	if strings.Contains(view(), " F2 save ") {
		t.Fatalf("an unchanged form shows the save bar:\n%s", view())
	}
	focusField(t, m, "description")
	clearField(t, m)
	typeText(t, m, "after")
	if got := view(); !strings.Contains(got, " F2 save ") || !strings.Contains(got, "before") {
		t.Fatalf("a changed row lacks the save bar or its last saved value:\n%s", got)
	}
	saveForm(t, m, path)
	openEntryForm(t, m, sectionConnections, "wiki")
	if got := view(); strings.Contains(got, " F2 save ") || strings.Contains(got, "before") {
		t.Fatalf("the saved form still counts as changed:\n%s", got)
	}
}

// A secret never reaches what the form shows as the last saved value: not typed, not changed, not saved.
func TestTheLastSavedValueNeverShowsASecret(t *testing.T) {
	const first, second = "canary-first-4c1e", "canary-second-9a7d"
	m, _ := startServiceForm(t)
	sizedModel(m, 140, 40)
	at := slices.IndexFunc(m.fields, func(f field) bool { return f.kind == fieldText && !f.hidden })
	m.fields = append(m.fields, field{label: "passphrase", kind: fieldMasked, text: first, section: m.fields[at].section})
	m.editing = "wiki"
	m.keepPristine()
	for _, f := range m.pristineRows {
		if strings.Contains(f.text, first) {
			t.Fatal("the saved rows keep the masked text")
		}
	}
	seen := m.render()
	for i := range m.fields {
		if m.fields[i].kind == fieldMasked {
			m.fields[i].text = second
			m.focus = i
		}
	}
	m.kf = nil
	seen += m.render() + m.pristine
	for _, secret := range []string{first, second} {
		if strings.Contains(ansi.Strip(seen), secret) {
			t.Errorf("the form shows %q", secret)
		}
	}
}
