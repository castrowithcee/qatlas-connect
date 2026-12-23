package nextcloud

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const eventExtrasBase = `{"calendar":"personal","summary":"Review","start":"2026-03-10T09:00:00Z",` +
	`"end":"2026-03-10T10:00:00Z"`

var eventExtraNames = []string{"VALARM", "CATEGORIES", "URL", "TRANSP", "CLASS"}

func createdEventBody(t *testing.T, extra string) string {
	t.Helper()
	calls, _ := eventFixture(t, func() (*http.Response, error) { return eventChanged(http.StatusCreated, "n1"), nil })
	if _, err := eventWrite(t, eventTools, []string{"calendar"}, eventsCreate.ID, eventExtrasBase+extra+"}", true); err != nil {
		t.Fatal(err)
	}
	return (*calls)[len(*calls)-1].body
}

func TestEventsCreateWritesExtras(t *testing.T) {
	data := createdEventBody(t, `,"categories":["a,b"],"url":"https://example.com/a?b=1,2;3","transp":"TRANSPARENT",`+
		`"class":"CONFIDENTIAL","alarms":[{"trigger":"-PT15M"}]`)
	for _, line := range []string{"CATEGORIES:a\\,b", "URL:https://example.com/a?b=1,2;3", "TRANSP:TRANSPARENT",
		"CLASS:CONFIDENTIAL", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "DESCRIPTION:Review"} {
		if !strings.Contains(data, "\r\n"+line+"\r\n") {
			t.Errorf("missing line %q in\n%s", line, data)
		}
	}
}

func TestEventsCreateWithoutExtrasAddsNothing(t *testing.T) {
	data := createdEventBody(t, "")
	for _, name := range eventExtraNames {
		if strings.Contains(data, name) {
			t.Errorf("unexpected %s in\n%s", name, data)
		}
	}
}

func TestEventExtrasAreRefusedBeforeAnyRequest(t *testing.T) {
	calls, _ := eventFixture(t, func() (*http.Response, error) { return eventChanged(http.StatusCreated, "n1"), nil })
	update := strings.TrimSuffix(eventUpdateArgs, "}")
	for operation, args := range map[string][]string{
		eventsCreate.ID: {
			eventExtrasBase + `,"url":"ftp://example.com/a"}`,
			eventExtrasBase + `,"transp":"BUSY"}`,
			eventExtrasBase + `,"alarms":[{"trigger":"-PT15M","action":"EMAIL"}]}`,
		},
		eventsUpdate.ID: {
			update + `,"categories":["a"]}`, update + `,"url":"https://example.com/a"}`,
			update + `,"transp":"OPAQUE"}`, update + `,"class":"PUBLIC"}`, update + `,"alarms":[{"trigger":"-PT15M"}]}`,
		},
	} {
		for _, arg := range args {
			_, err := eventWrite(t, eventTools, []string{"calendar"}, operation, arg, true)
			var invalid *application.InvalidRequestError
			if !errors.As(err, &invalid) {
				t.Errorf("%s %s: err = %v, want a refusal", operation, arg, err)
			}
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("calls = %d, want none", len(*calls))
	}
}
