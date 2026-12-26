package manage

import (
	"testing"
	"time"
)

func TestParseLimit(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"45m": 45 * time.Minute, " 2H30M ": 150 * time.Minute, "3d": 72 * time.Hour, "36500d": 36500 * 24 * time.Hour,
	} {
		if got, err := ParseLimit(text); err != nil || got != want {
			t.Errorf("ParseLimit(%q) = %v, %v, want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "0m", "-5m", "10", "5s", "m", "36501m", "36500d1m", "99999999999999999999d", "unlimited", "1.5h"} {
		if got, err := ParseLimit(text); err == nil {
			t.Errorf("ParseLimit(%q) = %v, want an error", text, got)
		}
	}
	for _, step := range LimitSteps() {
		if _, err := ParseLimit(step); err != nil {
			t.Error(err)
		}
	}
}
