package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A limit that does not read locks the connection; only a duration chosen on purpose replaces it.
func TestUnreadableLimitStaysUntilADurationIsChosen(t *testing.T) {
	const limit = "2030-13-45"
	open := func() (*Model, string) {
		valid := config.FormatActiveUntil(tuiNow)
		_, path := timedModel(t, config.Connection{ActiveUntil: valid})
		raw, err := os.ReadFile(path)
		mustNoError(t, err)
		// The core refuses to write such a limit, so it only gets there by hand.
		mustNoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), valid, limit, 1)), 0o600))
		m, err := buildModel(config.NewStore(path, wikiRegistry(t)), nil, nil, &redact.Redactor{})
		mustNoError(t, err)
		m.now = func() time.Time { return tuiNow }
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 60})
		openEntryForm(t, m, sectionConnections, "wiki")
		return m, path
	}
	m, path := open()
	if got := m.fieldValue(activeForLabel); !strings.Contains(got, limit) {
		t.Fatalf("row = %q, want it to name the unreadable limit", got)
	}
	focusField(t, m, "description")
	typeText(t, m, "changed")
	got := saveForm(t, m, path)
	if got.ActiveUntil != limit || got.Description != "changed" || !got.Off(tuiNow) {
		t.Errorf("saved = %+v, want the new description and the connection still locked", got)
	}

	for steps, want := range map[int]string{1: "", 2: "2030-01-02T09:10:00Z"} {
		m, path := open()
		focusField(t, m, activeForLabel)
		for range steps {
			press(t, m, "right")
		}
		if got := saveForm(t, m, path).ActiveUntil; got != want {
			t.Errorf("%d steps: active_until = %q, want %q", steps, got, want)
		}
	}
}
