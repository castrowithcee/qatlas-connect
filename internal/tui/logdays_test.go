package tui

import (
	"testing"
	"time"
)

// Opening the Logs shows the day it is then, unless the user chose a day or a range.
func TestLogsOpenOnTheDayItIsUnlessOneWasChosen(t *testing.T) {
	f := newLogFixture(t)
	f.append("cli", "", "op.any", "wiki", "success")
	m := f.wideModel(true, f.localToday())
	now := time.Date(2030, 1, 2, 23, 59, 0, 0, time.Local)
	m.now = func() time.Time { return now }
	m.logs = newLogView(now)
	reopen := func(days int) {
		t.Helper()
		now = now.AddDate(0, 0, days)
		pump(t, m, "1", "4")
	}
	expect := func(step string, mode logMode, from, to string) {
		t.Helper()
		gotFrom, gotTo := m.logs.bounds()
		if m.logs.mode != mode || gotFrom != from || gotTo != to {
			t.Fatalf("%s: mode %v from %s to %s, want %v from %s to %s", step, m.logs.mode, gotFrom, gotTo, mode, from, to)
		}
	}
	reopen(0)
	expect("opened", logModeDay, "2030-01-02", "2030-01-02")
	reopen(1)
	expect("after midnight", logModeDay, "2030-01-03", "2030-01-03")

	// The range the heatmap widens a day to is not a choice of the user.
	deliver(m, m.setLogTab(logTabActivity))
	reopen(1)
	expect("after the heatmap", logModeDay, "2030-01-04", "2030-01-04")

	m.openLogDateDialog()
	pump(t, m, "f2")
	reopen(1)
	expect("with a day chosen", logModeDay, "2030-01-04", "2030-01-04")

	m.logs.setFocus(logFocusBar, false)
	pump(t, m, "right")
	expect("range chosen", logModeRange, "2029-12-30", "2030-01-05")
	reopen(1)
	expect("with a range chosen", logModeRange, "2029-12-30", "2030-01-05")
}
