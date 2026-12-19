package genericdav

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

func ics(component string, lines ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\nBEGIN:" + component + "\r\n" +
		strings.Join(lines, "\r\n") + "\r\nEND:" + component + "\r\nEND:VCALENDAR\r\n"
}

const vcard = "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:c-1\r\nFN:Ada Example\r\nEMAIL:ada@example.org\r\nEND:VCARD\r\n"

// invoke runs one tool of the provider on a fake server.
func invoke(t *testing.T, f *fake, handler capability.Handler, targets []string, args string) (any, error) {
	t.Helper()
	useTransport(t, f)
	freeLimiter(t, f.URL+"/dav/")
	return handler(context.Background(), resolved(f.URL+"/dav/", targets...), resolver(nil), nil, json.RawMessage(args))
}

func TestEventsListAndGetOnAGenericServer(t *testing.T) {
	long := strings.Repeat("a", 200) + ".ics"
	tooLong := strings.Repeat("b", 300) + ".ics"
	report := multistatus(
		objectXML(calHome+"work/standup.ics", "e1", "c:calendar-data",
			ics("VEVENT", "UID:u-1", "SUMMARY:Standup", "DTSTART:20260310T090000Z", "DTEND:20260310T093000Z")),
		objectXML(calHome+"work/"+long, "e2", "c:calendar-data",
			ics("VEVENT", "UID:u-2", "SUMMARY:Long id", "DTSTART:20260311T090000Z")),
		objectXML(calHome+"work/"+tooLong, "e3", "c:calendar-data",
			ics("VEVENT", "UID:u-3", "SUMMARY:Unaddressable", "DTSTART:20260312T090000Z")))
	f := newFake(t, serverOf(map[string]reply{
		"REPORT " + calHome + "work/":         {207, report, ""},
		"GET " + calHome + "work/standup.ics": {200, ics("VEVENT", "UID:u-1", "SUMMARY:Standup", "DTSTART:20260310T090000Z"), ""},
	}))
	out, err := invoke(t, f, tools.EventsList, []string{"calendar/work"},
		`{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`)
	if err != nil {
		t.Fatalf("list = %v", err)
	}
	page := out.(*dav.EventsPage)
	if page.Count != 2 || page.Events[0].ID != "standup.ics" || page.Events[1].ID != long {
		t.Errorf("page = %+v, want the entry with an id over 255 bytes left out", page)
	}
	if out, err = invoke(t, f, tools.EventsGet, []string{"calendar/work"}, `{"calendar":"work","id":"standup.ics"}`); err != nil ||
		out.(*dav.EventResult).Event.Summary != "Standup" {
		t.Errorf("get = %+v, %v", out, err)
	}
	if _, err = invoke(t, f, tools.EventsGet, []string{"calendar/work"},
		`{"calendar":"work","id":"`+tooLong+`"}`); err == nil {
		t.Error("an id over 255 bytes was accepted")
	}
}

func TestEntryOutsideTheCollectionStillEndsTheList(t *testing.T) {
	report := multistatus(objectXML(calHome+"other/x.ics", "e1", "c:calendar-data",
		ics("VEVENT", "UID:u-1", "SUMMARY:Elsewhere", "DTSTART:20260310T090000Z")))
	f := newFake(t, serverOf(map[string]reply{"REPORT " + calHome + "work/": {207, report, ""}}))
	_, err := invoke(t, f, tools.EventsList, []string{"calendar/work"},
		`{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`)
	if classOfErr(err) != provider.ClassInvalidResponse || !strings.Contains(err.Error(), "the server answered") {
		t.Errorf("err = %v", err)
	}
}

func TestEventOfAnotherServerEndsTheListWithoutContactingIt(t *testing.T) {
	other := newFake(t, serverOf(nil))
	report := multistatus(objectXML(other.URL+calHome+"work/x.ics", "e1", "c:calendar-data",
		ics("VEVENT", "UID:u-1", "SUMMARY:Elsewhere", "DTSTART:20260310T090000Z")))
	f := newFake(t, serverOf(map[string]reply{"REPORT " + calHome + "work/": {207, report, ""}}))
	_, err := invoke(t, f, tools.EventsList, []string{"calendar/work"},
		`{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`)
	if classOfErr(err) != provider.ClassForeignServer || len(other.requests()) != 0 {
		t.Errorf("err = %v, other saw %v", err, other.requests())
	}
}

func TestTasksListAndGet(t *testing.T) {
	report := multistatus(
		objectXML(calHome+"tasks/b.ics", "t2", "c:calendar-data", ics("VTODO", "UID:t-b", "SUMMARY:Later", "DUE:20260320T100000Z")),
		objectXML(calHome+"tasks/a.ics", "t1", "c:calendar-data", ics("VTODO", "UID:t-a", "SUMMARY:Sooner", "DUE:20260310T100000Z")),
		objectXML(calHome+"tasks/done.ics", "t3", "c:calendar-data",
			ics("VTODO", "UID:t-c", "SUMMARY:Done", "STATUS:COMPLETED", "COMPLETED:20260301T100000Z")),
		objectXML(calHome+"tasks/event.ics", "t4", "c:calendar-data", ics("VEVENT", "UID:e", "SUMMARY:Not a task", "DTSTART:20260310T090000Z")))
	f := newFake(t, serverOf(map[string]reply{
		"REPORT " + calHome + "tasks/":       {207, report, ""},
		"GET " + calHome + "tasks/a.ics":     {200, ics("VTODO", "UID:t-a", "SUMMARY:Sooner", "DUE:20260310T100000Z"), ""},
		"GET " + calHome + "tasks/event.ics": {200, ics("VEVENT", "UID:e", "SUMMARY:x", "DTSTART:20260310T090000Z"), ""},
		calHome + "tasks/":                   {207, multistatus(collectionXML(calHome+"tasks/", "c:calendar", "Tasks", "VTODO")), ""},
	}))
	out, err := invoke(t, f, tools.TasksList, []string{"calendar/tasks"}, `{"calendar":"tasks","state":"open"}`)
	if err != nil {
		t.Fatalf("list = %v", err)
	}
	page := out.(*dav.TasksPage)
	if page.Count != 2 || page.Tasks[0].ID != "a.ics" || page.Tasks[1].ID != "b.ics" || page.Tasks[0].ETag != "t1" {
		t.Errorf("page = %+v", page)
	}
	if out, err = invoke(t, f, tools.TasksGet, []string{"calendar/tasks"}, `{"calendar":"tasks","id":"a.ics"}`); err != nil ||
		out.(*dav.TaskResult).Task.Title != "Sooner" {
		t.Errorf("get = %+v, %v", out, err)
	}
	if _, err = invoke(t, f, tools.TasksGet, []string{"calendar/tasks"}, `{"calendar":"tasks","id":"event.ics"}`); err == nil ||
		!strings.Contains(err.Error(), "does not name a task") {
		t.Errorf("get of an event = %v", err)
	}
	if _, err = invoke(t, f, tools.TasksList, []string{"calendar/tasks"}, `{"calendar":"tasks","state":"later"}`); err == nil {
		t.Error("an unknown state was accepted")
	}
}

func TestTasksNeedACalendarThatAcceptsThem(t *testing.T) {
	probe := func(components ...string) map[string]reply {
		return map[string]reply{
			"REPORT " + calHome + "work/": {207, multistatus(), ""},
			calHome + "work/":             {207, multistatus(collectionXML(calHome+"work/", "c:calendar", "Work", components...)), ""},
		}
	}
	for name, tc := range map[string]struct {
		components []string
		accepted   bool
	}{
		"VTODO listed":       {[]string{"VEVENT", "VTODO"}, true},
		"no component list":  {nil, true},
		"only VEVENT listed": {[]string{"VEVENT"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, serverOf(probe(tc.components...)))
			_, err := invoke(t, f, tools.TasksList, []string{"calendar/work"}, `{"calendar":"work"}`)
			if (err == nil) != tc.accepted || err != nil && !strings.Contains(err.Error(), "does not support tasks") {
				t.Errorf("err = %v, want accepted = %v", err, tc.accepted)
			}
		})
	}
}

func TestContactsListAndGet(t *testing.T) {
	report := multistatus(
		objectXML(bookHome+"main/ada.vcf", "c1", "card:address-data", vcard),
		objectXML(bookHome+"main/broken.vcf", "c2", "card:address-data", "not a card"))
	f := newFake(t, serverOf(map[string]reply{
		"REPORT " + bookHome + "main/":     {207, report, ""},
		"GET " + bookHome + "main/ada.vcf": {200, vcard, ""},
	}))
	out, err := invoke(t, f, tools.ContactsList, []string{"addressbook/main"}, `{"addressbook":"main"}`)
	if err != nil {
		t.Fatalf("list = %v", err)
	}
	if page := out.(*dav.ContactsPage); page.Count != 1 || page.Contacts[0].Email != "ada@example.org" {
		t.Errorf("page = %+v", page)
	}
	if out, err = invoke(t, f, tools.ContactsGet, []string{"addressbook/main"}, `{"addressbook":"main","id":"ada.vcf"}`); err != nil ||
		out.(*dav.ContactResult).Contact.Name != "Ada Example" {
		t.Errorf("get = %+v, %v", out, err)
	}
}

func TestUnboundCollectionIsRefusedBeforeAnyRequest(t *testing.T) {
	f := newFake(t, serverOf(nil))
	_, err := invoke(t, f, tools.EventsList, []string{"calendar/work"},
		`{"calendar":"tasks","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`)
	if classOfErr(err) != provider.ClassPermission || len(f.requests()) != 0 {
		t.Errorf("err = %v, requests = %v", err, f.requests())
	}
}
