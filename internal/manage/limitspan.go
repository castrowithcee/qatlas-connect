package manage

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// LimitCustom is the choice beside LimitSteps that asks for a typed duration.
const LimitCustom = "custom"

// maxLimitUnits keeps a typed duration far inside what a time can hold, so the sum cannot overflow.
const maxLimitUnits = 36500

// LimitSteps are the durations every surface offers for a time limit, as ParseLimit reads them.
func LimitSteps() []string { return []string{"10m", "15m", "30m", "1h", "4h", "8h", "24h"} }

// ParseLimit reads a positive duration of days, hours and minutes, such as 45m, 2h30m or 3d.
func ParseLimit(text string) (time.Duration, error) {
	invalid := fmt.Errorf("%q is not a duration: use positive days, hours and minutes such as 45m, 2h30m or 3d, "+
		"at most %d of each", text, maxLimitUnits)
	units := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}
	var total time.Duration
	for rest := strings.ToLower(strings.TrimSpace(text)); rest != ""; {
		digits := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' })
		if digits < 1 {
			return 0, invalid
		}
		n, err := strconv.Atoi(rest[:digits])
		unit, ok := units[rest[digits]]
		if err != nil || n > maxLimitUnits || !ok {
			return 0, invalid
		}
		if total += time.Duration(n) * unit; total > maxLimitUnits*24*time.Hour {
			return 0, invalid
		}
		rest = rest[digits+1:]
	}
	if total <= 0 {
		return 0, invalid
	}
	return total, nil
}

// LimitEnd is the end of a limit of span set at now, as the configuration file keeps it.
func LimitEnd(now time.Time, span time.Duration) string {
	return config.FormatActiveUntil(now.Add(span))
}

// LimitText is how a person reads an end that LimitEnd wrote: the instant in local time.
func LimitText(until string) string { return approval.ActiveUntilText(until) }
