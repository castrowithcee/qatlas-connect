package googlebusinessprofile

import (
	"strings"
	"testing"
)

const recurrenceSchedule = `"schedule":{"start_date":{"year":2026,"month":12,"day":4},"start_time":{"hours":9,"minutes":0},` +
	`"end_date":{"year":2026,"month":12,"day":4},"end_time":{"hours":18,"minutes":0}}`

func recurringEvent(info string) string {
	return `,"event":{"title":"Market",` + recurrenceSchedule + info + `}`
}

func TestLocalPostsRecurrenceIsConfirmedAndSent(t *testing.T) {
	for name, c := range map[string]struct{ info, summary, sent string }{
		"daily": {`{"daily_pattern":{},"series_end_time":"2027-01-31T00:00:00+01:00"}`,
			"repeats daily until 2027-01-31T00:00:00+01:00",
			`{"dailyPattern":{},"seriesEndTime":"2027-01-31T00:00:00+01:00"}`},
		"weekly": {`{"weekly_pattern":{"days_of_week":["MONDAY","SUNDAY"]}}`,
			"repeats weekly on MONDAY, SUNDAY with no end of the series", `{"weeklyPattern":{"daysOfWeek":["MONDAY","SUNDAY"]}}`},
		"weekly without days": {`{"weekly_pattern":{}}`, "repeats weekly on the weekday of the event start",
			`{"weeklyPattern":{}}`},
		"monthly day": {`{"monthly_pattern":{"day_of_month":15}}`, "repeats monthly on day 15", `{"monthlyPattern":{"dayOfMonth":15}}`},
		"monthly occurrence": {`{"monthly_pattern":{"day_of_week_occurrence":"LAST"}}`,
			"repeats monthly on the LAST weekday of the event start", `{"monthlyPattern":{"dayOfWeekOccurrence":"LAST"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			extra := recurringEvent(`,"recurrence_info":` + c.info)
			for op, args := range map[string]string{
				localPostsCreateID: createOf("EVENT", extra),
				localPostsUpdateID: `{"local_post":"` + postOne + `","topic_type":"EVENT","update_mask":["event"]` + extra + `}`,
			} {
				env, _ := postsEnvironment(t)
				if summary := env.postConfirmation(t, op, "w-all", args); !strings.Contains(summary, c.summary) {
					t.Errorf("%s: summary %q lacks %q", op, summary, c.summary)
				}
				env.noRequests(t)
				if _, err := env.change(t, op, "w-all", args); err != nil {
					t.Fatal(err)
				}
				calls, _ := env.fake.calls()
				if len(calls) != 1 || !strings.Contains(calls[0].body, `"recurrenceInfo":`+c.sent) {
					t.Errorf("%s: requests = %+v", op, calls)
				}
			}
		})
	}
}

func TestLocalPostsWithoutRecurrenceSendTheSameRequest(t *testing.T) {
	env, _ := postsEnvironment(t)
	args := createOf("EVENT", recurringEvent(""))
	if summary := env.postConfirmation(t, localPostsCreateID, "w-all", args); strings.Contains(summary, "repeats") {
		t.Errorf("summary = %q", summary)
	}
	if _, err := env.change(t, localPostsCreateID, "w-all", args); err != nil {
		t.Fatal(err)
	}
	const want = `{"event":{"schedule":{"endDate":{"day":4,"month":12,"year":2026},` +
		`"endTime":{"hours":18,"minutes":0,"nanos":0,"seconds":0},"startDate":{"day":4,"month":12,"year":2026},` +
		`"startTime":{"hours":9,"minutes":0,"nanos":0,"seconds":0}},"title":"Market"},"topicType":"EVENT"}`
	if calls, _ := env.fake.calls(); len(calls) != 1 || calls[0].body != want {
		t.Errorf("requests = %+v", calls)
	}
}

func TestLocalPostsRefuseAWrongRecurrenceBeforeIO(t *testing.T) {
	env, _ := postsEnvironment(t)
	for name, info := range map[string]string{
		"no pattern":       `{}`,
		"two patterns":     `{"daily_pattern":{},"weekly_pattern":{}}`,
		"daily member":     `{"daily_pattern":{"every":2}}`,
		"unknown member":   `{"daily_pattern":{},"count":3}`,
		"unknown weekday":  `{"weekly_pattern":{"days_of_week":["DAY_OF_WEEK_UNSPECIFIED"]}}`,
		"weekday twice":    `{"weekly_pattern":{"days_of_week":["MONDAY","MONDAY"]}}`,
		"monthly empty":    `{"monthly_pattern":{}}`,
		"monthly both":     `{"monthly_pattern":{"day_of_month":1,"day_of_week_occurrence":"FIRST"}}`,
		"day 32":           `{"monthly_pattern":{"day_of_month":32}}`,
		"unknown rank":     `{"monthly_pattern":{"day_of_week_occurrence":"FIFTH"}}`,
		"end without zone": `{"daily_pattern":{},"series_end_time":"2027-01-31T00:00:00"}`,
		"end not a date":   `{"daily_pattern":{},"series_end_time":"2027-02-30T00:00:00Z"}`,
	} {
		_, err := env.change(t, localPostsCreateID, "w-all",
			createOf("EVENT", recurringEvent(`,"recurrence_info":`+info)))
		if err == nil || !isInvalidRequest(err) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	env.noRequests(t)
}

func TestLocalPostsGetShowsTheRecurrence(t *testing.T) {
	for _, pattern := range []string{`"dailyPattern":{}`, `"weeklyPattern":{"daysOfWeek":["FRIDAY"]}`,
		`"monthlyPattern":{"dayOfMonth":4}`, `"monthlyPattern":{"dayOfWeekOccurrence":"FIRST"}`} {
		env, f := postsEnvironment(t)
		f.post = `{"name":"` + postOne + `","state":"RECURRING","event":{"title":"Market","recurrenceInfo":{` +
			`"seriesEndTime":"2027-01-31T00:00:00Z",` + pattern + `},"recurringInstanceTime":"2026-12-11T09:00:00Z"}}`
		out, err := env.invoke(t, localPostsGetID, "all", `{"local_post":"`+postOne+`"}`)
		if err != nil {
			t.Fatal(err)
		}
		event := out["event"].(map[string]any)
		info := mustJSON(event["recurrenceInfo"])
		kind := strings.ToUpper(pattern[1:strings.Index(pattern, "Pattern")])
		if !strings.Contains(info, `"occurrencePattern":"`+kind+`"`) || pattern != `"dailyPattern":{}` && !strings.Contains(info, pattern) || !strings.Contains(info, "2027-01-31") ||
			event["recurringInstanceTime"] != "2026-12-11T09:00:00Z" || out["state"] != "RECURRING" {
			t.Errorf("%s: answer = %v", pattern, out)
		}
	}
}
