package dav

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

func wrapICS(component string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\n" + component + "END:VCALENDAR\r\n")
}

const berlinZone = "BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\nBEGIN:STANDARD\r\nDTSTART:19701025T030000\r\n" +
	"TZOFFSETFROM:+0200\r\nTZOFFSETTO:+0100\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n"

func setOf(names ...string) map[string]bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return set
}

func hasLines(t *testing.T, body string, want bool, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if strings.Contains(body, line) != want {
			t.Errorf("contains(%q) = %v in\n%s", line, !want, body)
		}
	}
}

func replaceTask(t *testing.T, stored string, input TaskInput, named ...string) (string, error) {
	t.Helper()
	input.Title = "T"
	draft, err := NewTaskDraft("update task", "p", input)
	if err != nil {
		t.Fatal(err)
	}
	current, err := testServer.ExistingTaskOf("update task", wrapICS(stored))
	if err != nil {
		t.Fatal(err)
	}
	return draft.Replace("update task", current, setOf(append(named, "title")...), time.Now())
}

const storedTask = berlinZone + "BEGIN:VTODO\r\nUID:u\r\nSUMMARY:Old\r\nDESCRIPTION;LANGUAGE=de:Text\r\n" +
	"STATUS:IN-PROCESS\r\nPRIORITY:3\r\nDUE:20260310T100000Z\r\nPERCENT-COMPLETE:40\r\nCATEGORIES:a,b\r\n" +
	"CATEGORIES:c\r\nDTSTART;TZID=Europe/Berlin:20260309T090000\r\nLOCATION;LANGUAGE=de:Lager\r\n" +
	"URL;VALUE=URI:https://example.com/a\r\nEND:VTODO\r\n"

func TestTaskReplaceKeepsEveryOmittedMemberAndRemovesEveryEmptiedOne(t *testing.T) {
	kept, err := replaceTask(t, storedTask, TaskInput{})
	if err != nil {
		t.Fatal(err)
	}
	for name, lines := range map[string][]string{
		"description": {"DESCRIPTION;LANGUAGE=de:Text"}, "status": {"STATUS:IN-PROCESS"}, "priority": {"PRIORITY:3"},
		"due": {"DUE:20260310T100000Z"}, "percent": {"PERCENT-COMPLETE:40"},
		"categories": {"CATEGORIES:a,b", "CATEGORIES:c"},
		"start":      {"DTSTART;TZID=Europe/Berlin:20260309T090000", "BEGIN:VTIMEZONE"},
		"location":   {"LOCATION;LANGUAGE=de:Lager"}, "url": {"URL;VALUE=URI:https://example.com/a"},
	} {
		t.Run(name, func(t *testing.T) {
			hasLines(t, kept, true, lines...)
			removed, err := replaceTask(t, storedTask, TaskInput{}, name)
			if err != nil {
				t.Fatal(err)
			}
			hasLines(t, removed, false, lines...)
		})
	}
}

func TestTaskReplaceKeepsStatusPercentAndTimesInLine(t *testing.T) {
	done := "BEGIN:VTODO\r\nUID:u\r\nSTATUS:COMPLETED\r\nPERCENT-COMPLETE:100\r\nCOMPLETED:20260101T000000Z\r\nEND:VTODO\r\n"
	kept, err := replaceTask(t, done, TaskInput{})
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, kept, true, "STATUS:COMPLETED", "PERCENT-COMPLETE:100", "COMPLETED:20260101T000000Z")
	reopened, err := replaceTask(t, done, TaskInput{Status: "NEEDS-ACTION"}, "status")
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, reopened, false, "COMPLETED:", "PERCENT-COMPLETE")
	completed, err := replaceTask(t, storedTask, TaskInput{Status: "COMPLETED"}, "status")
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, completed, true, "PERCENT-COMPLETE:100", "\r\nCOMPLETED:")
	if _, err := replaceTask(t, done, TaskInput{Percent: 50}, "percent"); err == nil {
		t.Error("percent of a completed task was accepted")
	}
	start := "BEGIN:VTODO\r\nUID:u\r\nDTSTART;VALUE=DATE:20260309\r\nEND:VTODO\r\n"
	for _, due := range []string{"2026-03-09", "2026-03-10T09:00:00Z"} {
		if _, err := replaceTask(t, start, TaskInput{Due: due}, "due"); err == nil {
			t.Errorf("due %s was accepted", due)
		}
	}
	if _, err := replaceTask(t, start, TaskInput{Due: "2026-03-10"}, "due"); err != nil {
		t.Errorf("fitting due: %v", err)
	}
}

func replaceEvent(t *testing.T, stored string, input EventInput, named ...string) (string, error) {
	t.Helper()
	input.Summary = "S"
	update, err := NewEventUpdate("update event", "p", input, setOf(append(named, "summary", "start")...))
	if err != nil {
		return "", err
	}
	current, err := testServer.ExistingEventOf("update event", wrapICS(stored))
	if err != nil {
		t.Fatal(err)
	}
	return update.Replace(current, time.Now())
}

const storedMeeting = "BEGIN:VEVENT\r\nUID:u\r\nDTSTART;TZID=Europe/Berlin:20260310T090000\r\n" +
	"DTEND;TZID=Europe/Berlin:20260310T100000\r\nDESCRIPTION;LANGUAGE=de:Text\r\nLOCATION:Raum\r\n" +
	"STATUS:TENTATIVE\r\nRRULE:FREQ=DAILY;COUNT=3\r\nORGANIZER;CN=Bo:mailto:bo@example.org\r\n" +
	"ATTENDEE;PARTSTAT=ACCEPTED:mailto:al@example.org\r\nCATEGORIES:a,b\r\nCATEGORIES:c\r\n" +
	"URL:https://example.com/a\r\nTRANSP:TRANSPARENT\r\nCLASS:PRIVATE\r\nX-ROOM;X-P=1:7\r\nGEO:1;2\r\n" +
	"BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nDESCRIPTION:one\r\nEND:VALARM\r\n" +
	"BEGIN:VALARM\r\nACTION:EMAIL\r\nTRIGGER:-P1D\r\nDESCRIPTION:two\r\nEND:VALARM\r\nEND:VEVENT\r\n"

var meetingStart = EventInput{Start: "2026-03-10T09:00:00"}

func TestEventReplaceKeepsEveryOmittedMemberAndRemovesEveryEmptiedOne(t *testing.T) {
	kept, err := replaceEvent(t, storedMeeting, meetingStart)
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, kept, true, "DTSTART;TZID=Europe/Berlin:20260310T090000", "DTEND;TZID=Europe/Berlin:20260310T100000",
		"X-ROOM;X-P=1:7", "GEO:1;2")
	for name, lines := range map[string][]string{
		"description": {"DESCRIPTION;LANGUAGE=de:Text"}, "location": {"LOCATION:Raum"}, "status": {"STATUS:TENTATIVE"},
		"rrule": {"RRULE:FREQ=DAILY;COUNT=3"}, "organizer": {"ORGANIZER;CN=Bo:mailto:bo@example.org"},
		"attendees":  {"ATTENDEE;PARTSTAT=ACCEPTED:mailto:al@example.org"},
		"categories": {"CATEGORIES:a,b", "CATEGORIES:c"}, "url": {"URL:https://example.com/a"},
		"transp": {"TRANSP:TRANSPARENT"}, "class": {"CLASS:PRIVATE"}, "alarms": {"DESCRIPTION:one", "ACTION:EMAIL"},
	} {
		t.Run(name, func(t *testing.T) {
			hasLines(t, kept, true, lines...)
			input := meetingStart
			if name == "organizer" {
				input.Organizer = &PersonInput{}
			}
			removed, err := replaceEvent(t, storedMeeting, input, name)
			if err != nil {
				t.Fatal(err)
			}
			hasLines(t, removed, false, lines...)
		})
	}
}

func TestEventReplaceTakesTheFormOfTheTimesFromTheStoredEvent(t *testing.T) {
	allDay := "BEGIN:VEVENT\r\nUID:u\r\nDTSTART;VALUE=DATE:20260310\r\nDTEND;VALUE=DATE:20260313\r\nEND:VEVENT\r\n"
	body, err := replaceEvent(t, allDay, EventInput{Start: "2026-03-11"})
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, body, true, "DTSTART;VALUE=DATE:20260311", "DTEND;VALUE=DATE:20260313")
	oneDay, err := replaceEvent(t, allDay, EventInput{Start: "2026-03-10", AllDay: true}, "end", "all_day")
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, oneDay, true, "DTEND;VALUE=DATE:20260311")
	timed, err := replaceEvent(t, allDay, EventInput{Start: "2026-03-11T09:00:00Z", End: "2026-03-11T10:00:00Z"},
		"all_day", "end")
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, timed, true, "DTSTART:20260311T090000Z", "DTEND:20260311T100000Z")
	utc, err := replaceEvent(t, storedMeeting,
		EventInput{Start: "2026-03-10T07:00:00Z", End: "2026-03-10T08:00:00Z"}, "timezone", "end")
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, utc, true, "DTSTART:20260310T070000Z", "DTEND:20260310T080000Z")
}

func TestEventReplaceRefusesWhatNoLongerFitsTheNewStart(t *testing.T) {
	excluded := "BEGIN:VEVENT\r\nUID:u\r\nDTSTART:20260310T090000Z\r\nRRULE:FREQ=DAILY\r\nEXDATE:20260311T090000Z\r\nEND:VEVENT\r\n"
	bounded := "BEGIN:VEVENT\r\nUID:u\r\nDTSTART:20260310T090000Z\r\nRRULE:FREQ=DAILY;UNTIL=20260320T090000Z\r\nEND:VEVENT\r\n"
	meeting := "BEGIN:VEVENT\r\nUID:u\r\nDTSTART:20260310T090000Z\r\nDTEND:20260310T100000Z\r\nEND:VEVENT\r\n"
	same := EventInput{Start: "2026-03-10T09:00:00Z"}
	body, err := replaceEvent(t, excluded, same)
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, body, true, "EXDATE:20260311T090000Z", "RRULE:FREQ=DAILY")
	for name, call := range map[string]func() (string, error){
		"exdate with new start": func() (string, error) {
			return replaceEvent(t, excluded, EventInput{Start: "2026-03-10T08:00:00Z"})
		},
		"exdate without rrule": func() (string, error) { return replaceEvent(t, excluded, same, "rrule") },
		"until before start": func() (string, error) {
			return replaceEvent(t, bounded, EventInput{Start: "2026-04-01T09:00:00Z"})
		},
		"end before start": func() (string, error) {
			return replaceEvent(t, meeting, EventInput{Start: "2026-03-10T11:00:00Z"})
		},
	} {
		if _, err := call(); classOf(err) != provider.ClassProviderError {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}
}

const storedCard = "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:u\r\nFN:A\r\nN:Lovelace;Ada;;;\r\n" +
	"EMAIL;TYPE=work,pref:ada@example.org\r\nTEL;TYPE=CELL:+41 1\r\nADR;TYPE=home:;;Street;Town;;;\r\n" +
	"ORG:Acme;Unit\r\nTITLE:Boss\r\nBDAY:1815-12-10\r\nNOTE;LANGUAGE=de:line\r\nURL:https://example.org\r\n" +
	"NICKNAME;LANGUAGE=de:Ada\r\nitem1.CATEGORIES:a,b\\,c,\r\n d\r\nCATEGORIES:e\r\nEND:VCARD\r\n"

func replaceContact(t *testing.T, stored string, input ContactInput, named ...string) (string, error) {
	t.Helper()
	input.Name = "B"
	card, err := NewContactCard("update contact", input)
	if err != nil {
		t.Fatal(err)
	}
	_, body, err := testServer.ReplaceContact("update contact", []byte(stored), card, setOf(append(named, "name")...))
	return body, err
}

func TestReplaceContactKeepsEveryOmittedMemberAndRemovesEveryEmptiedOne(t *testing.T) {
	kept, err := replaceContact(t, storedCard, ContactInput{})
	if err != nil {
		t.Fatal(err)
	}
	hasLines(t, kept, true, "FN:B\r\n", "VERSION:3.0", "UID:u")
	hasLines(t, kept, false, "FN:A")
	for name, lines := range map[string][]string{
		"structured_name": {"N:Lovelace;Ada;;;"}, "emails": {"EMAIL;TYPE=work,pref:ada@example.org"},
		"phones": {"TEL;TYPE=CELL:+41 1"}, "addresses": {"ADR;TYPE=home:;;Street;Town;;;"},
		"organization": {"ORG:Acme;Unit"}, "title": {"TITLE:Boss"}, "birthday": {"BDAY:1815-12-10"},
		"note": {"NOTE;LANGUAGE=de:line"}, "urls": {"URL:https://example.org"},
		"nicknames":  {"NICKNAME;LANGUAGE=de:Ada\r\n"},
		"categories": {"item1.CATEGORIES:a,b\\,c,\r\n d\r\n", "CATEGORIES:e\r\n"},
	} {
		t.Run(name, func(t *testing.T) {
			hasLines(t, kept, true, lines...)
			removed, err := replaceContact(t, storedCard, ContactInput{}, name)
			if err != nil {
				t.Fatal(err)
			}
			hasLines(t, removed, false, lines...)
		})
	}
	encoded := strings.Replace(storedCard, "NOTE;LANGUAGE=de:", "NOTE;ENCODING=QUOTED-PRINTABLE:", 1)
	if _, err := replaceContact(t, encoded, ContactInput{}); err == nil {
		t.Error("quoted-printable was accepted")
	}
}
