package tui

import "github.com/castrowithcee/qatlas-connect/internal/invokelog"

// logBasis is what the numbers of the Details and Activity tabs follow from: the fill of the list, which every
// load and every filter makes anew, and the search over it. The zero basis is never in force.
type logBasis struct {
	fill  int
	query string
}

func (lv *logView) basis() logBasis { return logBasis{fill: lv.fills, query: lv.list.Query()} }

// logDerived keeps the numbers of the tabs from one drawing to the next.
type logDerived struct {
	// stats and sessions are what the two summary lists were last filled from.
	stats, sessions logBasis
	// days are the days of the heatmap for daysOf and the span of days drawn.
	days     []invokelog.DayActivity
	daysOf   logBasis
	daysSpan [2]string
	// computed counts the calculations over the shown rows.
	computed int
}

// heatActivity are the days of the heatmap from from to to.
func (lv *logView) heatActivity(from, to string) []invokelog.DayActivity {
	d, basis, span := &lv.derived, lv.basis(), [2]string{from, to}
	if d.daysOf != basis || d.daysSpan != span {
		d.days, d.daysOf, d.daysSpan = invokelog.DailyActivity(lv.heatDays(), from, to), basis, span
		d.computed++
	}
	return d.days
}
