package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The active-for row of a connection form: how long an active connection stays active. It follows the state
// row and is shown only while the state is active.
const (
	activeForLabel      = "active for"
	activeForUnlimited  = "unlimited"
	activeForCustom     = "custom"
	customDurationLabel = "custom duration"
	// maxCustomUnits keeps a typed duration far inside what a time can hold, so the sum cannot overflow.
	maxCustomUnits = 36500
)

// activeForSteps are the durations the row offers besides unlimited.
var activeForSteps = []struct {
	text string
	span time.Duration
}{{"10m", 10 * time.Minute}, {"15m", 15 * time.Minute}, {"30m", 30 * time.Minute}, {"1h", time.Hour}, {"4h", 4 * time.Hour}, {"8h", 8 * time.Hour}, {"24h", 24 * time.Hour}}

// timeNow is the time the form and the list judge a limit at.
func (m *Model) timeNow() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

// activeForField is the active-for row of conn. A connection that is active and has a limit gets its
// remaining time, expired, or the limit that does not read as the first and selected choice, which keeps the limit
// when saved as it is, so a connection a malformed limit locks stays locked.
// A disabled connection starts without one: switching it on sets a new duration.
func (m *Model) activeForField(conn config.Connection) field {
	choices := []string{activeForUnlimited}
	for _, step := range activeForSteps {
		choices = append(choices, step.text)
	}
	choices = append(choices, activeForCustom)
	// lead stands for the limit the connection already has.
	lead := ""
	if at, ok := conn.Until(); ok {
		if lead = remainingText(at, m.timeNow()); lead != expiredText {
			lead = tr(tActiveLeft, lead)
		}
	} else if conn.ActiveUntil != "" {
		lead = tr(tActiveUnreadable, m.logText(conn.ActiveUntil))
	}
	f := choiceField(activeForLabel, choices, activeForUnlimited).withHint(tr(tActiveActiveForHint)).withDetail(tr(tActiveActiveForDetail))
	if lead != "" && !conn.Disabled {
		f.choices = append([]string{lead}, choices...)
		f.index, f.keep = 0, conn.ActiveUntilCanonical()
	}
	f.hidden = conn.Disabled
	return f
}

// customDurationField is the row that takes the duration typed for the custom choice.
func customDurationField() field {
	f := textField(customDurationLabel, "", false).withHint(tr(tActiveCustomHint)).withDetail(tr(tActiveCustomDetail))
	f.hidden = true
	return f
}

// syncActiveFor shows the active-for row only while the state row reads active, and the custom duration row
// only while that row reads custom.
func (m *Model) syncActiveFor() {
	active := m.fieldValue(stateLabel) == stateActive
	if f := m.field(activeForLabel); f != nil {
		f.hidden = !active
	}
	if f := m.field(customDurationLabel); f != nil {
		f.hidden = !active || m.fieldValue(activeForLabel) != activeForCustom
	}
}

// parseCustomDuration reads a positive duration of days, hours and minutes, such as 45m, 2h30m or 3d.
func parseCustomDuration(text string) (time.Duration, error) {
	var total time.Duration
	rest := strings.ToLower(strings.TrimSpace(text))
	for rest != "" {
		digits := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' })
		if digits < 1 {
			return 0, errors.New(tr(tActiveCustomInvalid, text))
		}
		n, err := strconv.Atoi(rest[:digits])
		if err != nil || n > maxCustomUnits {
			return 0, errors.New(tr(tActiveCustomInvalid, text))
		}
		unit, ok := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[rest[digits]]
		if !ok {
			return 0, errors.New(tr(tActiveCustomInvalid, text))
		}
		total += time.Duration(n) * unit
		if total > maxCustomUnits*24*time.Hour {
			return 0, errors.New(tr(tActiveCustomInvalid, text))
		}
		rest = rest[digits+1:]
	}
	if total <= 0 {
		return 0, errors.New(tr(tActiveCustomInvalid, text))
	}
	return total, nil
}

// activeUntilValue is the active_until the form saves: none unless the state is active and a duration or the
// kept instant is chosen.
func (m *Model) activeUntilValue() (string, error) {
	f := m.field(activeForLabel)
	if f == nil || m.fieldValue(stateLabel) != stateActive {
		return "", nil
	}
	choice := f.value()
	if choice == activeForUnlimited {
		return "", nil
	}
	if choice == activeForCustom {
		span, err := parseCustomDuration(m.fieldValue(customDurationLabel))
		if err != nil {
			return "", err
		}
		return config.FormatActiveUntil(m.timeNow().Add(span)), nil
	}
	for _, step := range activeForSteps {
		if choice == step.text {
			return config.FormatActiveUntil(m.timeNow().Add(step.span)), nil
		}
	}
	return f.keep, nil
}

// connectionStateText is the state column of the connection list: disabled, expired, active with the time
// that remains, or plain active.
func (m *Model) connectionStateText(conn config.Connection) string {
	if conn.Disabled {
		return stateDisabled
	}
	if conn.ActiveUntil == "" {
		return stateActive
	}
	at, ok := conn.Until()
	if !ok {
		return expiredText
	}
	if text := remainingText(at, m.timeNow()); text != expiredText {
		return stateActive + " " + text
	}
	return expiredText
}

const expiredText = "expired"

// stateCell is connectionStateText as the state column draws it.
func connectionStateCell(text string) string {
	if rest, ok := strings.CutPrefix(text, stateActive); ok {
		return valueText(stateLabel, stateActive) + rest
	}
	return valueText(stateLabel, text)
}

// remainingText is the time left until at, rounded down to minutes, or expired once it has passed.
func remainingText(at, now time.Time) string {
	left := at.Sub(now)
	switch {
	case left <= 0:
		return expiredText
	case left < time.Minute:
		return "<1m"
	case left < time.Hour:
		return fmt.Sprintf("%dm", int(left.Minutes()))
	case left < 24*time.Hour:
		return fmt.Sprintf("%dh%dm", int(left.Hours()), int(left.Minutes())%60)
	}
	return fmt.Sprintf("%dd%dh", int(left.Hours())/24, int(left.Hours())%24)
}
