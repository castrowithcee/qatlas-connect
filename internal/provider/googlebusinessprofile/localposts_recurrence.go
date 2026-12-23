package googlebusinessprofile

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// The recurrence of the event of a local post (RecurrenceInfo of the v4 LocalPost reference): the arguments, their
// checks, the confirmation, the request members, and the answer.

var (
	localPostWeekdays    = []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY"}
	localPostOccurrences = []string{"FIRST", "SECOND", "THIRD", "FOURTH", "LAST"}
)

var (
	localPostRecurrenceSchema = localPostSchemaOf(nil, "series_end_time", localPostWhenSchema,
		"daily_pattern", localPostSchemaOf(nil),
		"weekly_pattern", localPostSchemaOf(nil, "days_of_week", `{"type":"array","minItems":1,"maxItems":7,`+
			`"uniqueItems":true,"items":{"type":"string","enum":`+mustJSON(localPostWeekdays)+`}}`),
		"monthly_pattern", localPostSchemaOf(nil, "day_of_month", `{"type":"integer","minimum":1,"maximum":31}`,
			"day_of_week_occurrence", `{"type":"string","enum":`+mustJSON(localPostOccurrences)+`}`))
	localPostRecurrenceOut = objectSchema("occurrencePattern", stringSchema,
		"seriesEndTime", stringSchema, "dailyPattern", objectSchema(),
		"weeklyPattern", objectSchema("daysOfWeek", arraySchema(stringSchema)),
		"monthlyPattern", objectSchema("dayOfMonth", integerSchema, "dayOfWeekOccurrence", stringSchema))
)

type (
	localPostWeeklyArg struct {
		DaysOfWeek []string `json:"days_of_week"`
	}
	localPostMonthlyArg struct {
		DayOfMonth *int    `json:"day_of_month"`
		Occurrence *string `json:"day_of_week_occurrence"`
	}
	localPostRecurrenceArg struct {
		SeriesEndTime *string              `json:"series_end_time"`
		Daily         *struct{}            `json:"daily_pattern"`
		Weekly        *localPostWeeklyArg  `json:"weekly_pattern"`
		Monthly       *localPostMonthlyArg `json:"monthly_pattern"`
	}

	localPostWeekly struct {
		DaysOfWeek list[short] `json:"daysOfWeek,omitempty"`
	}
	localPostMonthly struct {
		DayOfMonth integer `json:"dayOfMonth,omitzero"`
		Occurrence short   `json:"dayOfWeekOccurrence,omitempty"`
	}
	localPostRecurrence struct {
		// OccurrencePattern is derived: an answer drops empty objects, so a daily pattern, or a weekly one without
		// days, would otherwise be missing.
		OccurrencePattern string            `json:"occurrencePattern,omitempty"`
		SeriesEndTime     short             `json:"seriesEndTime,omitempty"`
		Daily             *struct{}         `json:"dailyPattern,omitempty"`
		Weekly            *localPostWeekly  `json:"weeklyPattern,omitempty"`
		Monthly           *localPostMonthly `json:"monthlyPattern,omitempty"`
	}
)

func (r *localPostRecurrence) UnmarshalJSON(b []byte) error {
	type plain localPostRecurrence
	if err := json.Unmarshal(b, (*plain)(r)); err != nil {
		return err
	}
	switch {
	case r.Daily != nil:
		r.OccurrencePattern = "DAILY"
	case r.Weekly != nil:
		r.OccurrencePattern = "WEEKLY"
	case r.Monthly != nil:
		r.OccurrencePattern = "MONTHLY"
	default:
		r.OccurrencePattern = ""
	}
	return nil
}

func localPostRecurrenceOK(r *localPostRecurrenceArg) error {
	if r == nil {
		return nil
	}
	patterns := 0
	for _, given := range []bool{r.Daily != nil, r.Weekly != nil, r.Monthly != nil} {
		if given {
			patterns++
		}
	}
	if patterns != 1 {
		return invalidArgument("event.recurrence_info needs exactly one of daily_pattern, weekly_pattern, monthly_pattern")
	}
	if r.SeriesEndTime != nil {
		if err := localPostTimestampOK("event.recurrence_info.series_end_time", *r.SeriesEndTime); err != nil {
			return err
		}
	}
	if r.Weekly != nil {
		return localPostWeeklyOK(r.Weekly)
	}
	if r.Monthly != nil {
		return localPostMonthlyOK(r.Monthly)
	}
	return nil
}

func localPostWeeklyOK(w *localPostWeeklyArg) error {
	for i, day := range w.DaysOfWeek {
		if !slices.Contains(localPostWeekdays, day) || slices.Contains(w.DaysOfWeek[:i], day) {
			return invalidArgument("event.recurrence_info.weekly_pattern.days_of_week must name each of " +
				strings.Join(localPostWeekdays, ", ") + " at most once")
		}
	}
	return nil
}

func localPostMonthlyOK(m *localPostMonthlyArg) error {
	const name = "event.recurrence_info.monthly_pattern"
	switch {
	case (m.DayOfMonth == nil) == (m.Occurrence == nil):
		return invalidArgument(name + " needs exactly one of day_of_month and day_of_week_occurrence")
	case m.DayOfMonth != nil && (*m.DayOfMonth < 1 || *m.DayOfMonth > 31):
		return invalidArgument(name + ".day_of_month must be 1 to 31")
	case m.Occurrence != nil && !slices.Contains(localPostOccurrences, *m.Occurrence):
		return invalidArgument(name + ".day_of_week_occurrence must be one of " + strings.Join(localPostOccurrences, ", "))
	}
	return nil
}

// localPostRecurrenceNote names the pattern and the end of a series for the confirmation: a confirmed post then
// appears publicly again and again.
func localPostRecurrenceNote(r *localPostRecurrenceArg) string {
	if r == nil {
		return ""
	}
	note := "; repeats "
	switch {
	case r.Daily != nil:
		note += "daily"
	case r.Weekly != nil && len(r.Weekly.DaysOfWeek) > 0:
		note += "weekly on " + strings.Join(r.Weekly.DaysOfWeek, ", ")
	case r.Weekly != nil:
		note += "weekly on the weekday of the event start"
	case r.Monthly.DayOfMonth != nil:
		note += "monthly on day " + strconv.Itoa(*r.Monthly.DayOfMonth)
	default:
		note += "monthly on the " + *r.Monthly.Occurrence + " weekday of the event start"
	}
	if r.SeriesEndTime == nil {
		return note + " with no end of the series"
	}
	return note + " until " + *r.SeriesEndTime
}

// localPostPutRecurrence adds the given recurrence to the event of a request.
func localPostPutRecurrence(event map[string]any, r *localPostRecurrenceArg) {
	if r == nil {
		return
	}
	info := map[string]any{}
	if r.SeriesEndTime != nil {
		info["seriesEndTime"] = *r.SeriesEndTime
	}
	if r.Daily != nil {
		info["dailyPattern"] = struct{}{}
	}
	if w := r.Weekly; w != nil {
		pattern := map[string]any{}
		if len(w.DaysOfWeek) > 0 {
			pattern["daysOfWeek"] = w.DaysOfWeek
		}
		info["weeklyPattern"] = pattern
	}
	if m := r.Monthly; m != nil {
		pattern := map[string]any{}
		if m.DayOfMonth != nil {
			pattern["dayOfMonth"] = *m.DayOfMonth
		}
		if m.Occurrence != nil {
			pattern["dayOfWeekOccurrence"] = *m.Occurrence
		}
		info["monthlyPattern"] = pattern
	}
	event["recurrenceInfo"] = info
}
