package nextcloud

import (
	"net/http"
	"strings"
	"testing"
)

func lastBody(t *testing.T, calls *[]call, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return (*calls)[len(*calls)-1].body
}

// keptAfterUpdate checks that every line of the created object, apart from the rewritten ones, is still there.
func keptAfterUpdate(t *testing.T, created, updated string) {
	t.Helper()
	for _, line := range strings.Split(created, "\r\n") {
		rewritten := strings.HasPrefix(line, "DTSTAMP") || strings.HasPrefix(line, "LAST-MODIFIED")
		if !rewritten && !strings.Contains(updated, line+"\r\n") && !strings.HasSuffix(updated, line) {
			t.Errorf("lost %q in\n%s", line, updated)
		}
	}
}

func stored(code int) func() (*http.Response, error) {
	return func() (*http.Response, error) { return eventChanged(code, "n1"), nil }
}

func TestTaskCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	created := createdTaskBody(t, `,"description":"d","status":"IN-PROCESS","priority":3,"percent":40,`+
		`"start":"2026-03-09","due":"2026-03-10","categories":["a"],"location":"l","url":"https://example.com/a"`)
	calls, _ := taskFixture(t, taskStore{data: created}, taskDone(http.StatusNoContent))
	_, err := eventWrite(t, taskTools, []string{"calendar"}, tasksUpdate.ID,
		`{"calendar":"tasks","id":"errand.ics","etag":"e1","title":"Send invoice"}`, true)
	keptAfterUpdate(t, created, lastBody(t, calls, err))
}

func TestEventCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	calls, _ := eventFixture(t, stored(http.StatusCreated))
	_, err := eventWrite(t, eventTools, []string{"calendar"}, eventsCreate.ID,
		eventExtrasBase+`,"description":"d","location":"l","status":"TENTATIVE","rrule":"FREQ=DAILY;COUNT=2",`+
			`"organizer":{"address":"bo@example.org"},"attendees":[{"address":"al@example.org","name":"Al"}],`+
			`"categories":["a"],"alarms":[{"trigger":"-PT15M"}],"url":"https://example.com/a","class":"PRIVATE",`+
			`"transp":"TRANSPARENT"}`, true)
	created := lastBody(t, calls, err)
	calls = serve(t, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == methodPropfind && r.URL.Path == eventCalendarPath:
			return eventCalendarAnswer(fullRights, "VEVENT"), nil
		case r.Method == methodPropfind:
			return eventAnswer("e1", created, fullRights), nil
		}
		return eventChanged(http.StatusNoContent, "n2"), nil
	})
	start := created[strings.Index(created, "DTSTART"):]
	start = start[strings.Index(start, ":")+1 : strings.Index(start, "\r\n")]
	arg := start[:4] + "-" + start[4:6] + "-" + start[6:11] + ":" + start[11:13] + ":" + start[13:]
	_, err = eventWrite(t, eventTools, []string{"calendar/personal"}, eventsUpdate.ID,
		`{"calendar":"personal","id":"standup.ics","etag":"e1","summary":"`+summaryOf(created)+`","start":"`+arg+`"}`, true)
	updated := lastBody(t, calls, err)
	keptAfterUpdate(t, strings.Replace(created, "SEQUENCE", "", 1), updated)
}

func summaryOf(data string) string {
	rest := data[strings.Index(data, "SUMMARY:")+len("SUMMARY:"):]
	return rest[:strings.Index(rest, "\r\n")]
}

func TestContactCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	created := createdContactBody(t, `,"structured_name":{"family":"L"},"emails":[{"value":"a@example.org","type":"work"}],`+
		`"phones":[{"value":"1"}],"addresses":[{"street":"s"}],"organization":"o","title":"t","birthday":"2000-01-02",`+
		`"note":"n","urls":["https://example.com"],"nicknames":["x"],"categories":["y"]`)
	calls, _ := contactFixture(t, created, stored(http.StatusNoContent))
	_, err := contactWrite(t, contactTools, []string{"addressbook"}, contactsUpdate.ID,
		`{"addressbook":"contacts","id":"ada.vcf","etag":"e1","name":"`+fnOf(created)+`"}`, true)
	keptAfterUpdate(t, created, lastBody(t, calls, err))
}

func fnOf(data string) string {
	rest := data[strings.Index(data, "\r\nFN:")+len("\r\nFN:"):]
	return rest[:strings.Index(rest, "\r\n")]
}

func TestEveryUpdateAcceptsTheEmptyValues(t *testing.T) {
	calls, _ := eventFixture(t, stored(http.StatusNoContent))
	_, err := eventWrite(t, eventTools, []string{"calendar/personal"}, eventsUpdate.ID,
		`{"calendar":"personal","id":"standup.ics","etag":"e1","summary":"S","start":"2026-03-10T09:00:00Z",`+
			`"end":"2026-03-10T10:00:00Z","description":"","location":"","timezone":"","rrule":"","status":"",`+
			`"organizer":{},"attendees":[],"categories":[],"alarms":[],"url":"","transp":"","class":""}`, true)
	lastBody(t, calls, err)
	calls, _ = taskFixture(t, taskStore{}, taskDone(http.StatusNoContent))
	_, err = eventWrite(t, taskTools, []string{"calendar"}, tasksUpdate.ID,
		`{"calendar":"tasks","id":"errand.ics","etag":"e1","title":"T","description":"","status":"","priority":0,`+
			`"due":"","percent":0,"categories":[],"start":"","location":"","url":""}`, true)
	lastBody(t, calls, err)
	calls, _ = contactFixture(t, plainCard, stored(http.StatusNoContent))
	_, err = contactWrite(t, contactTools, []string{"addressbook"}, contactsUpdate.ID,
		`{"addressbook":"contacts","id":"ada.vcf","etag":"e1","name":"A","structured_name":{},"emails":[],"phones":[],`+
			`"addresses":[],"organization":"","title":"","birthday":"","note":"","urls":[],"nicknames":[],"categories":[]}`, true)
	lastBody(t, calls, err)
}
