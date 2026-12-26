package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The active-for row of a connection form: how long an active connection stays active. It follows the state
// row and is shown only while the state is active.
const (
	activeForLabel      = "active for"
	activeForUnlimited  = "unlimited"
	activeForCustom     = manage.LimitCustom
	customDurationLabel = "custom duration"
)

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
	choices := append(append([]string{activeForUnlimited}, manage.LimitSteps()...), activeForCustom)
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

// parseCustomDuration is manage.ParseLimit with the error in the language of the interface.
func parseCustomDuration(text string) (time.Duration, error) {
	span, err := manage.ParseLimit(text)
	if err != nil {
		return 0, errors.New(tr(tActiveCustomInvalid, text))
	}
	return span, nil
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
		choice = m.fieldValue(customDurationLabel)
	} else if !slices.Contains(manage.LimitSteps(), choice) {
		return f.keep, nil
	}
	span, err := parseCustomDuration(choice)
	if err != nil {
		return "", err
	}
	return manage.LimitEnd(m.timeNow(), span), nil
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
