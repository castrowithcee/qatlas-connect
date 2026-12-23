package infomaniakdav

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/emersion/go-ical"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func createEventBody(t *testing.T, extra string) string {
	t.Helper()
	calls := serve(t, writeFake(t, func(*http.Request) (*http.Response, error) { return empty(201, `"e1"`), nil }))
	if _, err := invokeWrite(invokeEventsCreate, `{"calendar":"work","summary":"Review",`+
		`"start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z"`+extra+`}`); err != nil {
		t.Fatal(err)
	}
	writes := writesOf(calls)
	if len(writes) != 1 {
		t.Fatalf("writes = %d, want 1", len(writes))
	}
	return writes[0].body
}

func TestEventsCreateWritesExtras(t *testing.T) {
	data := createEventBody(t, `,"categories":["a,b","c;d"],"url":"https://example.com/a?b=1,2;3",`+
		`"transp":"TRANSPARENT","class":"CONFIDENTIAL","alarms":[`+
		`{"trigger":"-PT15M","trigger_related":"END","duration":"PT5M","repeat":2,"description":"x\r\nEND:VALARM"},`+
		`{"trigger":"20260309T090000Z"}]`)
	for _, line := range []string{
		"CATEGORIES:a\\,b,c\\;d", "URL:https://example.com/a?b=1,2;3", "TRANSP:TRANSPARENT", "CLASS:CONFIDENTIAL",
		"ACTION:DISPLAY", "TRIGGER;RELATED=END:-PT15M", "DURATION:PT5M", "REPEAT:2", "DESCRIPTION:x\\nEND:VALARM",
		"TRIGGER;VALUE=DATE-TIME:20260309T090000Z", "DESCRIPTION:Review",
	} {
		if !strings.Contains(data, "\r\n"+line+"\r\n") {
			t.Errorf("missing line %q in\n%s", line, data)
		}
	}
	event := decodeICS(t, data).Events()[0]
	if len(event.Children) != 2 || event.Children[0].Name != ical.CompAlarm {
		t.Fatalf("children = %d, want 2 alarms", len(event.Children))
	}
}

func TestEventsCreateWithoutExtrasAddsNothing(t *testing.T) {
	data := createEventBody(t, "")
	for _, name := range []string{"CATEGORIES", "URL", "TRANSP", "CLASS", "VALARM"} {
		if strings.Contains(data, name) {
			t.Errorf("unexpected %s in\n%s", name, data)
		}
	}
}

func TestEventsCreateRefusesInvalidExtrasBeforeAnyIO(t *testing.T) {
	calls := serve(t, writeFake(t, nil))
	for _, extra := range []string{
		`"categories":["a\nb"]`, `"categories":[" "]`, `"url":"https://example.com/\r\nX-A:1"`,
		`"url":"ftp://example.com/a"`, `"transp":"BUSY"`, `"class":"SECRET"`, `"alarms":[{}]`,
		`"alarms":[{"trigger":"-PT15M\r\nACTION:EMAIL"}]`, `"alarms":[{"trigger":"PT"}]`,
		`"alarms":[{"trigger":"-PT15M","repeat":2}]`,
		`"alarms":[{"trigger":"-PT15M","duration":"-PT5M","repeat":2}]`,
		`"alarms":[{"trigger":"20260309T090000Z","trigger_related":"END"}]`,
		`"alarms":[{"trigger":"-PT15M","description":"a\u0000"}]`,
	} {
		if _, err := invokeWrite(invokeEventsCreate, `{"calendar":"work","summary":"Review",`+
			`"start":"2026-03-10T09:00:00Z","end":"2026-03-10T10:00:00Z",`+extra+`}`); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%s was accepted", extra)
		}
	}
	// The schema refuses an action; the decoder does so too when it is bypassed.
	if _, err := invokeWrite(invokeEventsCreate, `{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00Z",`+
		`"end":"2026-03-10T10:00:00Z","alarms":[{"trigger":"-PT15M","action":"EMAIL"}]}`); err == nil {
		t.Error("an alarm action was accepted")
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %d, want none", len(*calls))
	}
}
