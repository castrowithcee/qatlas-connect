package googlebusinessprofile

import (
	"fmt"
	"regexp"
	"time"
)

// The dates, clock times, and publication times of local posts.

// localPostWhenPattern is the RFC 3339 form of a Timestamp; time.Parse alone also takes a comma before the
// fraction.
const localPostWhenPattern = `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})$`

const localPostWhenSchema = `{"type":"string","maxLength":35,"pattern":"` + localPostWhenPattern +
	`","x-form":"YYYY-MM-DDThh:mm:ssZ"}`

var localPostWhenForm = regexp.MustCompile(localPostWhenPattern)

func localPostDateOK(name string, d *localPostDateArg) error {
	if d == nil {
		return invalidArgument(name + " is required")
	}
	if d.Year < 1 || d.Year > 9999 || d.Month < 1 || d.Month > 12 || d.Day < 1 {
		return invalidArgument(name + " is not a valid date")
	}
	if t := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC); t.Day() != d.Day {
		return invalidArgument(name + " is not a valid date")
	}
	return nil
}

func localPostTimeOK(name string, v *localPostTimeArg) error {
	switch {
	case v == nil:
		return invalidArgument(name + " is required")
	case v.Hours < 0 || v.Hours > 23 || v.Minutes < 0 || v.Minutes > 59 || v.Seconds < 0 || v.Seconds > 59 ||
		v.Nanos < 0 || v.Nanos > 999999999:
		return invalidArgument(name + " must be hours 0 to 23, minutes 0 to 59, seconds 0 to 59, nanos 0 to 999999999")
	}
	return nil
}

func (d localPostDateArg) at(v localPostTimeArg) time.Time {
	return time.Date(d.Year, time.Month(d.Month), d.Day, v.Hours, v.Minutes, v.Seconds, v.Nanos, time.UTC)
}

func localPostClock(d *localPostDateArg, v *localPostTimeArg) string {
	out := fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", d.Year, d.Month, d.Day, v.Hours, v.Minutes, v.Seconds)
	if v.Nanos != 0 {
		out += fmt.Sprintf(".%09d", v.Nanos)
	}
	return out
}

func localPostScheduledOK(a localPostArguments) error {
	if a.Scheduled == nil {
		return nil
	}
	if a.TopicType == "ALERT" {
		return invalidArgument("scheduled_time does not apply to a post of type ALERT")
	}
	if _, err := time.Parse(time.RFC3339Nano, *a.Scheduled); err != nil || !localPostWhenForm.MatchString(*a.Scheduled) {
		return invalidArgument("scheduled_time must be a time in RFC 3339 form with Z or an offset, for example " +
			"2026-12-24T09:00:00Z")
	}
	return nil
}

// localPostWhenNote names the time of a scheduled post for the confirmation.
func localPostWhenNote(a localPostArguments) string {
	if a.Scheduled == nil {
		return ""
	}
	return " on " + *a.Scheduled
}

func localPostPutWhen(body map[string]any, a localPostArguments) {
	if a.Scheduled != nil {
		body["scheduledTime"] = *a.Scheduled
	}
}
