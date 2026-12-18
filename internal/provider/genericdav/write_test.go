package genericdav

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

const (
	eventPath = calHome + "work/standup.ics"
	taskPath  = calHome + "tasks/a.ics"
	cardPath  = bookHome + "main/ada.vcf"
)

var (
	eventData = ics("VEVENT", "UID:u-1", "SUMMARY:Standup", "DTSTART:20260310T090000Z", "DTEND:20260310T093000Z")
	taskData  = ics("VTODO", "UID:t-a", "SUMMARY:Sooner", "DUE:20260310T100000Z")
)

const (
	updateEvent = `{"calendar":"work","id":"standup.ics","etag":"e1","summary":"Standup",` +
		`"start":"2026-03-11T09:00:00Z","end":"2026-03-11T09:15:00Z"}`
	updateTask    = `{"calendar":"tasks","id":"a.ics","etag":"e1","title":"Sooner","status":"COMPLETED"}`
	updateContact = `{"addressbook":"main","id":"ada.vcf","etag":"e1","name":"Ada Example"}`
	deleteEvent   = `{"calendar":"work","id":"standup.ics","etag":"e1"}`
	deleteTask    = `{"calendar":"tasks","id":"a.ics","etag":"e1"}`
	deleteContact = `{"addressbook":"main","id":"ada.vcf","etag":"e1"}`
)

var allTargets = []string{"calendar/work", "calendar/tasks", "addressbook/main"}

// writeFake serves one event, one task, and one contact that carry the etag e1, and accepts every write.
func writeFake(t *testing.T, extra map[string]reply) *fake {
	t.Helper()
	replies := map[string]reply{
		"GET " + eventPath: {200, eventData, ""}, "GET " + taskPath: {200, taskData, ""},
		"GET " + cardPath: {200, vcard, ""},
		"PUT *":           {204, "", ""}, "DELETE *": {204, "", ""},
		calHome + "tasks/": {207, multistatus(collectionXML(calHome+"tasks/", "c:calendar", "Tasks", "VTODO")), ""},
	}
	for key, answer := range extra {
		replies[key] = answer
	}
	f := newFake(t, serverOf(replies))
	f.etags = map[string]string{"GET " + eventPath: `"e1"`, "GET " + taskPath: `"e1"`, "GET " + cardPath: `"e1"`,
		"PUT *": `"n1"`}
	return f
}

// writes returns the requests that change something.
func writes(f *fake) []recorded {
	var out []recorded
	for _, r := range f.requests() {
		if r.method == http.MethodPut || r.method == http.MethodDelete {
			out = append(out, r)
		}
	}
	return out
}

func TestCreateSendsOnePutThatNeverReplaces(t *testing.T) {
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		marker  string
		suffix  string
	}{
		"event":   {tools.EventsCreate, `{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z"}`, "BEGIN:VEVENT", ".ics"},
		"task":    {tools.TasksCreate, `{"calendar":"tasks","title":"Send invoice","due":"2026-03-10"}`, "BEGIN:VTODO", ".ics"},
		"contact": {tools.ContactsCreate, `{"addressbook":"main","name":"Ada Example"}`, "BEGIN:VCARD", ".vcf"},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, nil)
			out, err := invoke(t, f, tc.handler, allTargets, tc.args)
			if err != nil {
				t.Fatalf("create = %v", err)
			}
			raw, _ := json.Marshal(out)
			var result struct{ ID, UID, ETag string }
			_ = json.Unmarshal(raw, &result)
			sent := writes(f)
			if len(sent) != 1 || sent[0].method != http.MethodPut || sent[0].ifNoneMatch != "*" || sent[0].ifMatch != "" {
				t.Fatalf("writes = %+v", sent)
			}
			if !strings.HasSuffix(result.ID, tc.suffix) || result.ETag != "n1" || !strings.HasSuffix(sent[0].path, result.ID) ||
				!strings.Contains(sent[0].body, tc.marker) || !strings.Contains(sent[0].body, "UID:"+result.UID) {
				t.Errorf("result = %+v, write = %+v", result, sent[0])
			}
		})
	}
}

func TestReplaceKeepsTheUIDAndSendsIfMatch(t *testing.T) {
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		uid     string
	}{
		"event":   {tools.EventsUpdate, updateEvent, "UID:u-1"},
		"task":    {tools.TasksUpdate, updateTask, "UID:t-a"},
		"contact": {tools.ContactsUpdate, updateContact, "UID:c-1"},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, nil)
			if _, err := invoke(t, f, tc.handler, allTargets, tc.args); err != nil {
				t.Fatalf("update = %v", err)
			}
			sent := writes(f)
			if len(sent) != 1 || sent[0].method != http.MethodPut || sent[0].ifMatch != `"e1"` || sent[0].ifNoneMatch != "" ||
				!strings.Contains(sent[0].body, tc.uid) {
				t.Errorf("writes = %+v", sent)
			}
		})
	}
}

func TestDeleteReadsFirstThenSendsOneConditionalDelete(t *testing.T) {
	series := strings.Replace(eventData, "END:VCALENDAR", "BEGIN:VEVENT\r\nUID:u-1\r\nRECURRENCE-ID:20260311T090000Z\r\n"+
		"DTSTART:20260311T100000Z\r\nSUMMARY:Moved\r\nEND:VEVENT\r\nEND:VCALENDAR", 1)
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		extra   map[string]reply
	}{
		"event":                {tools.EventsDelete, deleteEvent, nil},
		"event with overrides": {tools.EventsDelete, deleteEvent, map[string]reply{"GET " + eventPath: {200, series, ""}}},
		"task":                 {tools.TasksDelete, deleteTask, nil},
		"contact":              {tools.ContactsDelete, deleteContact, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, tc.extra)
			out, err := invoke(t, f, tc.handler, allTargets, tc.args)
			if err != nil {
				t.Fatalf("delete = %v", err)
			}
			raw, _ := json.Marshal(out)
			sent := f.requests()
			last := sent[len(sent)-1]
			if !strings.Contains(string(raw), `"deleted":true`) || len(writes(f)) != 1 || last.method != http.MethodDelete ||
				last.ifMatch != `"e1"` || sent[len(sent)-2].method != http.MethodGet {
				t.Errorf("result = %s, requests = %+v", raw, sent)
			}
		})
	}
}

func TestStaleEtagAtThePreReadChangesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
	}{
		"update event": {tools.EventsUpdate, updateEvent}, "update task": {tools.TasksUpdate, updateTask},
		"update contact": {tools.ContactsUpdate, updateContact}, "delete event": {tools.EventsDelete, deleteEvent},
		"delete task": {tools.TasksDelete, deleteTask}, "delete contact": {tools.ContactsDelete, deleteContact},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, nil)
			f.etags = map[string]string{"GET " + eventPath: `"e9"`, "GET " + taskPath: `"e9"`, "GET " + cardPath: `"e9"`}
			_, err := invoke(t, f, tc.handler, allTargets, tc.args)
			if err == nil || !strings.Contains(err.Error(), "no longer matches the etag") || len(writes(f)) != 0 {
				t.Errorf("err = %v, writes = %+v", err, writes(f))
			}
		})
	}
}

func TestWeakEtagIsReportedAndComparedWithoutItsPrefix(t *testing.T) {
	f := writeFake(t, nil)
	f.etags = map[string]string{"GET " + eventPath: `W/"e1"`, "GET " + taskPath: `W/"e1"`, "GET " + cardPath: `W/"e1"`}
	out, err := invoke(t, f, tools.EventsGet, allTargets, `{"calendar":"work","id":"standup.ics"}`)
	if err != nil || out.(*dav.EventResult).Event.ETag != "e1" {
		t.Fatalf("get = %+v, %v", out, err)
	}
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
	}{
		"update event": {tools.EventsUpdate, updateEvent}, "update task": {tools.TasksUpdate, updateTask},
		"update contact": {tools.ContactsUpdate, updateContact}, "delete event": {tools.EventsDelete, deleteEvent},
		"delete task": {tools.TasksDelete, deleteTask}, "delete contact": {tools.ContactsDelete, deleteContact},
	} {
		before := len(writes(f))
		if _, err := invoke(t, f, tc.handler, allTargets, tc.args); err != nil {
			t.Errorf("%s = %v", name, err)
		}
		if sent := writes(f); len(sent) != before+1 || sent[before].ifMatch != `"e1"` {
			t.Errorf("%s writes = %+v", name, sent)
		}
	}
}

func TestMissingEtagAtThePreReadLeavesTheDecisionToIfMatch(t *testing.T) {
	f := writeFake(t, nil)
	f.etags = nil
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
	}{
		"update event": {tools.EventsUpdate, updateEvent}, "update task": {tools.TasksUpdate, updateTask},
		"delete event": {tools.EventsDelete, deleteEvent}, "delete task": {tools.TasksDelete, deleteTask},
	} {
		before := len(writes(f))
		if _, err := invoke(t, f, tc.handler, allTargets, tc.args); err != nil {
			t.Errorf("%s = %v", name, err)
		}
		if sent := writes(f); len(sent) != before+1 || sent[before].ifMatch != `"e1"` {
			t.Errorf("%s writes = %+v", name, sent)
		}
	}
}

func TestToolNeverChangesAnObjectOfAnotherKind(t *testing.T) {
	f := writeFake(t, map[string]reply{
		"GET " + calHome + "work/task.ics":   {200, taskData, ""},
		"GET " + calHome + "tasks/event.ics": {200, eventData, ""},
	})
	f.etags["GET "+calHome+"work/task.ics"] = `"e1"`
	f.etags["GET "+calHome+"tasks/event.ics"] = `"e1"`
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
		noun    string
	}{
		"delete event tool on a task":  {tools.EventsDelete, `{"calendar":"work","id":"task.ics","etag":"e1"}`, "an event"},
		"update event tool on a task":  {tools.EventsUpdate, strings.Replace(updateEvent, "standup.ics", "task.ics", 1), "an event"},
		"delete task tool on an event": {tools.TasksDelete, `{"calendar":"tasks","id":"event.ics","etag":"e1"}`, "a task"},
		"update task tool on an event": {tools.TasksUpdate, strings.Replace(updateTask, "a.ics", "event.ics", 1), "a task"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := invoke(t, f, tc.handler, allTargets, tc.args)
			if err == nil || !strings.Contains(err.Error(), "does not name "+tc.noun) {
				t.Errorf("err = %v", err)
			}
		})
	}
	if len(writes(f)) != 0 {
		t.Errorf("writes = %+v", writes(f))
	}
}

func TestPreconditionAnswersOfTheServer(t *testing.T) {
	f := writeFake(t, map[string]reply{"PUT *": {412, "", ""}})
	if _, err := invoke(t, f, tools.EventsCreate, allTargets,
		`{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z"}`); err == nil ||
		!strings.Contains(err.Error(), "already exists") {
		t.Errorf("create 412 = %v", err)
	}
	if _, err := invoke(t, f, tools.EventsUpdate, allTargets, updateEvent); err == nil ||
		!strings.Contains(err.Error(), "no longer matches the etag") {
		t.Errorf("update 412 = %v", err)
	}
}

func TestRefusedAndFailedWrites(t *testing.T) {
	for name, tc := range map[string]struct {
		status    int
		class     provider.Class
		uncertain bool
	}{
		"forbidden":    {http.StatusForbidden, provider.ClassPermission, false},
		"server error": {http.StatusServiceUnavailable, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, map[string]reply{"PUT *": {tc.status, "", ""}})
			_, err := invoke(t, f, tools.TasksUpdate, allTargets, updateTask)
			if err == nil || strings.Contains(err.Error(), "may have taken effect") != tc.uncertain ||
				tc.class != "" && classOfErr(err) != tc.class || len(writes(f)) != 1 {
				t.Errorf("err = %v, writes = %+v", err, writes(f))
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestTimeoutOfAWriteIsAnUnclearResultAndNotRepeated(t *testing.T) {
	f := writeFake(t, nil)
	useTransport(t, f)
	real, puts := transport, 0
	transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut {
			puts++
			return nil, context.DeadlineExceeded
		}
		return real.RoundTrip(r)
	})
	freeLimiter(t, f.URL+"/dav/")
	_, err := tools.EventsUpdate(context.Background(), resolved(f.URL+"/dav/", allTargets...), resolver(nil), nil,
		json.RawMessage(updateEvent))
	if classOfErr(err) != provider.ClassTimeout || !strings.Contains(err.Error(), "may have taken effect") || puts != 1 {
		t.Errorf("err = %v, puts = %d", err, puts)
	}
}

func TestRedirectOfAWriteIsNotFollowed(t *testing.T) {
	other := newFake(t, serverOf(nil))
	f := writeFake(t, map[string]reply{
		"PUT *":    {http.StatusTemporaryRedirect, "", other.URL + eventPath},
		"DELETE *": {http.StatusTemporaryRedirect, "", other.URL + eventPath},
	})
	for _, tc := range []struct {
		handler capability.Handler
		args    string
	}{{tools.EventsUpdate, updateEvent}, {tools.EventsDelete, deleteEvent}} {
		if _, err := invoke(t, f, tc.handler, allTargets, tc.args); err == nil {
			t.Error("a redirected write succeeded")
		}
	}
	if len(other.requests()) != 0 || len(writes(f)) != 2 {
		t.Errorf("other saw %v, writes = %+v", other.requests(), writes(f))
	}
}

func TestUnboundCollectionIsRefusedBeforeAnyWriteRequest(t *testing.T) {
	for name, tc := range map[string]struct {
		handler capability.Handler
		args    string
	}{
		"create event":   {tools.EventsCreate, `{"calendar":"tasks","summary":"x","start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z"}`},
		"update task":    {tools.TasksUpdate, strings.Replace(updateTask, `"tasks"`, `"free"`, 1)},
		"delete contact": {tools.ContactsDelete, strings.Replace(deleteContact, `"main"`, `"other"`, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, nil)
			_, err := invoke(t, f, tc.handler, []string{"calendar/work", "addressbook/main"}, tc.args)
			if classOfErr(err) != provider.ClassPermission || len(f.requests()) != 0 {
				t.Errorf("err = %v, requests = %v", err, f.requests())
			}
		})
	}
}

func TestTaskParentMustBeExactlyOneTaskOfTheCalendar(t *testing.T) {
	parent := objectXML(calHome+"tasks/p.ics", "p1", "c:calendar-data", ics("VTODO", "UID:p-1", "SUMMARY:Parent"))
	twin := objectXML(calHome+"tasks/q.ics", "p2", "c:calendar-data", ics("VTODO", "UID:p-1", "SUMMARY:Twin"))
	other := objectXML(calHome+"tasks/r.ics", "p3", "c:calendar-data", ics("VTODO", "UID:other", "SUMMARY:Ignored filter"))
	for name, tc := range map[string]struct {
		report string
		sent   bool
	}{
		"one parent":          {multistatus(parent), true},
		"filter ignored":      {multistatus(parent, other), true},
		"no parent":           {multistatus(), false},
		"only a foreign task": {multistatus(other), false},
		"two parents":         {multistatus(parent, twin), false},
	} {
		t.Run(name, func(t *testing.T) {
			f := writeFake(t, map[string]reply{"REPORT " + calHome + "tasks/": {207, tc.report, ""}})
			_, err := invoke(t, f, tools.TasksCreate, allTargets, `{"calendar":"tasks","title":"Child","parent_uid":"p-1"}`)
			sent := writes(f)
			if (err == nil) != tc.sent || len(sent) != map[bool]int{true: 1}[tc.sent] ||
				tc.sent && !strings.Contains(sent[0].body, "RELATED-TO:p-1") {
				t.Errorf("err = %v, writes = %+v", err, sent)
			}
			if err != nil && !strings.Contains(err.Error(), "parent_uid must name exactly one task") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestTaskCreateNeedsACalendarThatAcceptsTasks(t *testing.T) {
	f := writeFake(t, map[string]reply{
		calHome + "work/": {207, multistatus(collectionXML(calHome+"work/", "c:calendar", "Work", "VEVENT")), ""}})
	_, err := invoke(t, f, tools.TasksCreate, allTargets, `{"calendar":"work","title":"Child"}`)
	if err == nil || !strings.Contains(err.Error(), "does not support tasks") || len(writes(f)) != 0 {
		t.Errorf("err = %v, writes = %+v", err, writes(f))
	}
}
