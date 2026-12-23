package tui

import "testing"

// The Activity tab widens a day to a range; the bar names the range, so Day can be chosen again.
func TestFilterBarFollowsTheRangeOfTheActivityTab(t *testing.T) {
	f := activityLog(t)
	m := f.wideModel(false, f.localToday())
	deliver(m, m.setLogTab(logTabActivity))
	deliver(m, m.setLogTab(logTabTable))
	if got := m.logBar().Value(logBarMode); m.logs.mode != logModeRange || got != logModeChoice(logModeRange) {
		t.Fatalf("after Activity: mode %v, the bar shows %q, want the range in both", m.logs.mode, got)
	}
	m.logs.setFocus(logFocusBar, false)
	pump(t, m, "left")
	if got := m.logBar().Value(logBarMode); m.logs.mode != logModeDay || got != logModeChoice(logModeDay) {
		t.Errorf("Day chosen again: mode %v, the bar shows %q", m.logs.mode, got)
	}
}
