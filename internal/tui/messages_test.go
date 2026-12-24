package tui

import (
	"strings"
	"testing"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// clockedModel is a model at width by height with a clock the test sets.
func clockedModel(t *testing.T, w, h int) (*Model, *time.Time) {
	t.Helper()
	m := sizedModel(groupModel(t), w, h)
	now := time.Date(2030, 1, 2, 9, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	return m, &now
}

// The program ticks only while a toast stands: once for each tick that came, and never when idle.
func TestTheClockOfTheToastTicksOnlyWhileItStands(t *testing.T) {
	m, now := clockedModel(t, 100, 30)
	p := &program{Model: m}
	if _, cmd := p.Update(toastTickMsg{}); cmd != nil || p.ticking {
		t.Fatal("an editor without a toast ticks")
	}
	m.done("Saved.")
	if _, cmd := p.Update(nil); cmd == nil || !p.ticking {
		t.Fatal("a new toast starts no tick")
	}
	if _, cmd := p.Update(nil); cmd != nil {
		t.Fatal("a second message starts a second tick beside the first")
	}
	*now = now.Add(kittui.ToastDuration / 2)
	if _, cmd := p.Update(toastTickMsg{}); cmd == nil || m.said() != "Saved." {
		t.Fatalf("the toast stopped halfway: %q", m.said())
	}
	*now = now.Add(kittui.ToastDuration)
	if _, cmd := p.Update(toastTickMsg{}); cmd != nil || p.ticking || m.said() != "" {
		t.Fatalf("the toast %q ticks after its time", m.said())
	}
}

// A toast stands over the screen and over an open help, clear of the save bar, and a click takes it away without
// reaching what is below it.
func TestAToastStandsOverEverythingAndAClickClosesIt(t *testing.T) {
	for name, open := range map[string]func(m *Model){
		"list": func(m *Model) { openSectionByName(t, m, sectionServices) },
		"form": func(m *Model) {
			openEntryForm(t, m, sectionServices, "wiki-main")
			focusField(t, m, "base url")
			typeText(t, m, "x")
		},
		"help": func(m *Model) { m.openHelp() },
	} {
		m, _ := clockedModel(t, 100, 30)
		open(m)
		before := clickState(m)
		m.say("canary toast")
		view := ansi.Strip(m.render())
		assertViewFits(t, m.render(), 100, 30)
		if !strings.Contains(view, "canary toast") {
			t.Fatalf("%s: the toast is not shown:\n%s", name, view)
		}
		if name == "form" && !strings.Contains(view, " F2 save ") {
			t.Errorf("the toast covers the save bar:\n%s", view)
		}
		clickOn(t, m, "canary toast")
		if m.said() != "" || clickState(m) != before {
			t.Errorf("%s: a click on the toast: %q still stands or the screen changed:\n%s", name, m.said(), clickState(m))
		}
	}
}

// An error and a warning stay until the next action, however long nobody looks.
func TestAnErrorAndAWarningStay(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {minimumWidth, minimumHeight}} {
		m, now := clockedModel(t, size[0], size[1])
		openSectionByName(t, m, sectionServices)
		p := &program{Model: m}
		for text, set := range map[string]func(string){
			"canary error":   func(s string) { m.fail = s },
			"canary warning": m.warn,
		} {
			set(text)
			*now = now.Add(time.Hour)
			if _, cmd := p.Update(toastTickMsg{}); cmd != nil {
				t.Errorf("%s ticks", text)
			}
			if view := ansi.Strip(m.render()); !strings.Contains(view, text) {
				t.Errorf("%dx%d: the %s is gone after an hour:\n%s", size[0], size[1], text, view)
			}
			m.clearMessages()
			if view := ansi.Strip(m.render()); strings.Contains(view, text) {
				t.Errorf("%dx%d: the %s outlives the next action:\n%s", size[0], size[1], text, view)
			}
		}
	}
}
