package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// summaryFrom starts the setup from a connection with the given local access and goes on to its summary.
func summaryFrom(t *testing.T, paths []string, files config.Files) *Model {
	t.Helper()
	m, _ := templateModel(t)
	conn := m.cfg.Connections["github-ops"]
	conn.Paths, conn.Files = paths, files
	mustNoError(t, m.cfg.SetConnection("github-ops", conn))
	mustNoError(t, m.store.Save(m.cfg))
	syncRevision(t, m)
	m.screen = screenNav
	press(t, m, "g", "down", "enter", "enter", "ctrl+s", "ctrl+s", "ctrl+s", "ctrl+s")
	if m.screen != screenSummary {
		t.Fatalf("screen %v fail %q, want the summary", m.screen, m.fail)
	}
	return m
}

func TestSetupSummaryShowsTheLocalAccessOfTheTemplate(t *testing.T) {
	root := t.TempDir()
	project, other := filepath.Join(root, "project"), filepath.Join(root, "other")
	in, out := filepath.Join(root, "in"), filepath.Join(root, "out")
	view := func(m *Model) string { return strings.Join(strings.Fields(screenOf(m)), "") }

	plain := view(summaryFrom(t, nil, config.Files{}))
	for _, label := range []string{pathsLabel, filesReadLabel, filesWriteLabel} {
		if strings.Contains(plain, labelText(label)) {
			t.Errorf("a summary without local access names %q:\n%s", label, plain)
		}
	}
	m := summaryFrom(t, []string{project, other}, config.Files{Read: []string{in}, Write: []string{out}})
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	full := view(m)
	m.View()
	if strings.Contains(m.screenKeys, keysScroll) {
		t.Errorf("the footer names scroll keys for a summary that fits: %q", m.screenKeys)
	}
	for _, want := range []string{labelText(pathsLabel) + project, other, labelText(filesReadLabel) + in,
		labelText(filesWriteLabel) + out} {
		if !strings.Contains(full, want) {
			t.Errorf("the summary lacks %q:\n%s", want, screenOf(m))
		}
	}
}

func TestALongSetupSummaryScrollsToItsEnd(t *testing.T) {
	root := t.TempDir()
	var paths []string
	for i := range 60 {
		paths = append(paths, filepath.Join(root, fmt.Sprintf("dir-%02d", i)))
	}
	m := summaryFrom(t, paths, config.Files{})
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	m.View()
	if !strings.HasPrefix(m.screenKeys, keysScroll) {
		t.Errorf("the footer does not name the scroll keys: %q", m.screenKeys)
	}
	seen := map[string]bool{}
	for range 40 {
		view := screenOf(m)
		if m.tooSmall {
			t.Fatalf("the summary does not fit:\n%s", view)
		}
		for i := range paths {
			name := fmt.Sprintf("dir-%02d", i)
			seen[name] = seen[name] || strings.Contains(view, name)
		}
		press(t, m, "pgdown")
	}
	for name, ok := range seen {
		if !ok {
			t.Errorf("%s is never in view", name)
		}
	}
}
