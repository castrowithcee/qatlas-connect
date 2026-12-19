package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
)

// logStatus is what the chain and the check values say about one line, ordered from best to worst so the
// bar can show the worst of what it selects.
type logStatus int

const (
	logVerified logStatus = iota
	logUnverified
	logDamaged
	logGap
	logAltered
)

// label is the status as the screen shows it: always symbol and word together, so it reads without colour.
func (s logStatus) label() string {
	return tr([...]textID{tLogVerified, tLogUnverified, tLogDamaged, tLogGap, tLogAltered}[s])
}

func (s logStatus) style() lipgloss.Style {
	return [...]lipgloss.Style{styles.ok, styles.warning, styles.warning, styles.warning, styles.fail}[s]
}

// statusOf is the status of one line: damaged when it does not parse but a marker documents it; altered when
// it does not parse otherwise, fails its check value, or breaks the chain; a gap when entries are missing
// right before it; verified when its check value matched; unverified otherwise, which is a line without a
// check value or one nobody could check.
func statusOf(line invokelog.LineResult) logStatus {
	switch {
	case line.Chain == invokelog.ChainDamaged:
		return logDamaged
	case !line.Parsed || line.MAC == invokelog.MACInvalid || line.Chain != invokelog.ChainIntact:
		return logAltered
	case line.Missing > 0:
		return logGap
	case line.MAC == invokelog.MACValid:
		return logVerified
	}
	return logUnverified
}
