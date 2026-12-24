package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// twoLogDays opens the detail of an unreadable or a readable line of the second of two days, all days shown.
func twoLogDays(t *testing.T, open string) (*Model, *logFixture) {
	t.Helper()
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
	f := newLogFixture(t)
	writeLogTimes(t, f, []struct {
		when time.Time
		op   string
	}{
		{time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), "first.day.one"},
		{time.Date(2026, 11, 1, 13, 0, 0, 0, time.UTC), "first.day.two"},
		{time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC), "second.day.one"},
		{time.Date(2026, 11, 2, 13, 0, 0, 0, time.UTC), "second.day.two"},
	})
	f.edit("2026-11-02", func(lines [][]byte) [][]byte { return append(lines, []byte("not a log line")) })
	m := f.model(false, "2026-11-02")
	m.logs.mode = logModeAll
	m.handleLogsLoaded(m.loadLogs()().(logsLoadedMsg))
	press(t, m, "home")
	for range m.logs.rows {
		id, _ := m.logs.list.Selected()
		if row := m.logs.row(string(id)); row != nil && row.date == "2026-11-02" &&
			(row.line.Entry.Operation == open || !row.line.Parsed && open == "") {
			press(t, m, "enter")
			break
		}
		press(t, m, "down")
	}
	if m.screen != screenLogDetail {
		t.Fatalf("no detail of %q open: screen %v", open, m.screen)
	}
	return m, f
}

func deleteLogDay(t *testing.T, m *Model, f *logFixture, day string) {
	t.Helper()
	mustNoError(t, os.Remove(filepath.Join(f.logsDir(), day+".jsonl")))
	m.Update(m.reloadShownLogs()())
}

// The retention deletes an earlier day while a detail is open: the detail, the copy and the mark stay with
// their entry, also with a line that cannot be read.
func TestLogDetailKeepsItsEntryAfterAnEarlierDayIsDeleted(t *testing.T) {
	for _, open := range []string{"second.day.one", ""} {
		m, f := twoLogDays(t, open)
		id := m.logs.detail
		before := m.logDetailText(*m.logs.row(id))
		deleteLogDay(t, m, f, "2026-11-01")

		if len(m.logs.rows) != 3 || m.screen != screenLogDetail {
			t.Fatalf("after the reload: %d rows on screen %v", len(m.logs.rows), m.screen)
		}
		row := m.logs.row(m.logs.detail)
		if row == nil || row.line.Entry.Operation != open || row.line.Parsed != (open != "") {
			t.Fatalf("the detail of %q shows %+v", open, row)
		}
		if view := screenOf(m); open != "" && !strings.Contains(view, open) || strings.Contains(view, "second.day.two") {
			t.Errorf("the detail of %q shows another entry:\n%s", open, view)
		}
		if marked, _ := m.logs.list.Selected(); string(marked) != id {
			t.Errorf("the mark moved from %q to %q", id, marked)
		}
		got, ok := pressCopy(m)
		// Without the day before it the chain of the entry may read differently; the entry itself does not.
		if !ok || got != m.logDetailText(*row) || strings.Contains(before, open) != strings.Contains(got, open) {
			t.Errorf("c copied %q, want the entry of the detail", got)
		}
	}
}

// The day of the open entry itself is deleted: the rows stand there again, with a message that says why.
func TestLogDetailOfADeletedDayGoesBackToTheRows(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
		useLanguage(t, lang)
		m, f := twoLogDays(t, "second.day.one")
		deleteLogDay(t, m, f, "2026-11-02")
		if m.screen != screenLogs || m.said() != tr(tLogEntryGone) {
			t.Errorf("%s: screen %v said %q, want the rows and that the entry is gone", lang, m.screen, m.said())
		}
		if view := screenOf(m); !strings.Contains(view, "first.day.one") {
			t.Errorf("%s: the rows are not shown:\n%s", lang, view)
		}
	}
}
