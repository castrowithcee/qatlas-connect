package tui

import (
	"strings"
	"testing"

	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
	"github.com/charmbracelet/x/ansi"
)

// overviewOpen reports whether the action overview stands over the screen.
func overviewOpen(m *Model) bool {
	_, ok := m.modal.(vimActions)
	return ok
}

// k opens the action overview on every main page, the footer names it, and esc closes it again.
func TestKeyKOpensTheActionOverviewOnEveryMainPage(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	for s := section(0); s < sectionCount; s++ {
		openSectionByName(t, m, s)
		if !strings.Contains(ansi.Strip(footerText(m)), "k actions") {
			t.Errorf("%s: the footer does not name the action overview:\n%s", s.title(), footerText(m))
		}
		press(t, m, "k")
		if !overviewOpen(m) {
			t.Errorf("%s: k did not open the action overview (screen %v)", s.title(), m.screen)
			continue
		}
		if view := m.render(); !strings.Contains(view, "This screen") || !strings.Contains(view, "Everywhere") {
			t.Errorf("%s: the overview lacks its groups:\n%s", s.title(), view)
		}
		press(t, m, "esc")
		if overviewOpen(m) {
			t.Errorf("%s: esc left the action overview open", s.title())
		}
	}
}

// Where text is typed k stays a letter and f4 opens the overview, which the footer names there; K moves up
// where nothing is typed.
func TestKIsALetterInATextFieldAndKMovesUp(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionConnections)
	first, _ := m.selected()
	press(t, m, "down", "down")
	moved, _ := m.selected()
	press(t, m, "K")
	if up, _ := m.selected(); up == moved || overviewOpen(m) {
		t.Fatalf("K left the selection on %q (first %q), overview open %v", up, first, overviewOpen(m))
	}
	pressNew(t, m)
	if !m.typing() {
		t.Fatal("the new form does not start on a text field")
	}
	if foot := ansi.Strip(footerText(m)); !strings.Contains(foot, "F4 actions") || strings.Contains(foot, "k actions") {
		t.Errorf("the footer names the wrong key in a text field:\n%s", foot)
	}
	typeText(t, m, "k")
	if overviewOpen(m) || m.fields[m.focus].input.Value() != "k" {
		t.Fatalf("k in a text field: overview %v, text %q", overviewOpen(m), m.fields[m.focus].input.Value())
	}
	press(t, m, "f4")
	if !overviewOpen(m) {
		t.Fatal("f4 did not open the action overview in a text field")
	}
	press(t, m, "esc")
	if m.fields[m.focus].input.Value() != "k" {
		t.Errorf("the overview changed the text to %q", m.fields[m.focus].input.Value())
	}
}

// A key binding of tui.yaml that takes k does not stop the start: the editor falls back to the standard key
// and reports it.
func TestPrefsKeyBindingOnKIsReportedAndDoesNotStopTheStart(t *testing.T) {
	keepKeys(t)
	got, warnings := kitprefs.LoadWarnings(writePrefs(t, "keys:\n  save: k\n"), PrefsSchema())
	if len(warnings) != 1 || len(got.Keys) != 0 {
		t.Fatalf("keys %v, warnings %v: want the standard keys and one warning", got.Keys, warnings)
	}
	if line := prefsWarningLine(warnings); !strings.Contains(line, "keys.save k") {
		t.Errorf("the warning does not name the binding: %q", line)
	}
	applyKeys(got.Keys)
	if keyLabel(actSave) != "F2" || keyLabel(actActions) != "k" {
		t.Errorf("save %q, actions %q after the fallback", keyLabel(actSave), keyLabel(actActions))
	}
}
