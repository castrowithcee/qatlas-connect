package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func reloadModel(t *testing.T, f *logFixture) *Model {
	t.Helper()
	t.Setenv("LC_ALL", "en_US.UTF-8")
	m := f.model(false, f.localToday())
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 46})
	pump(t, m, "1")
	return m
}

func TestOverviewCountsTheCallsSinceItWasLastOpen(t *testing.T) {
	f := newLogFixture(t)
	f.append("cli", "", "op.first", "wiki", "success")
	m := reloadModel(t, f)
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Calls 1 ") {
		t.Fatalf("the Overview does not count the first call:\n%s", view)
	}
	pump(t, m, "4")
	f.append("cli", "", "op.second", "wiki", "success")
	pump(t, m, "1")
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Calls 2 ") || !strings.Contains(view, "op.second") {
		t.Errorf("the Overview opened again lacks the later call:\n%s", view)
	}
}

func TestOverviewDropsTheAnswerOfAnEarlierLoad(t *testing.T) {
	f := newLogFixture(t)
	f.append("cli", "", "op.first", "wiki", "success")
	m := reloadModel(t, f)
	earlier := m.loadOverviewActivity()()
	f.append("cli", "", "op.second", "wiki", "success")
	deliver(m, m.loadOverviewActivity())
	m.Update(earlier)
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Calls 2 ") {
		t.Errorf("the earlier answer replaced the later one:\n%s", view)
	}
}

func TestOverviewSaysThatTheLogCannotBeRead(t *testing.T) {
	f := newLogFixture(t)
	f.append("cli", "", "op.first", "wiki", "success")
	m := reloadModel(t, f)
	mustNoError(t, os.RemoveAll(f.logsDir()))
	mustNoError(t, os.WriteFile(f.logsDir(), nil, 0o600))
	pump(t, m, "4", "1")
	for _, size := range []struct{ width, height int }{{100, 46}, {160, 46}, {60, 40}} {
		m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		view := ansi.Strip(m.render())
		assertViewFits(t, view, size.width, size.height)
		if !strings.Contains(view, "error: the log cannot be read") || strings.Contains(view, "No calls logged yet") ||
			strings.Contains(view, "op.first") {
			t.Errorf("%dx%d: the Overview does not show the error alone:\n%s", size.width, size.height, view)
		}
	}
}
