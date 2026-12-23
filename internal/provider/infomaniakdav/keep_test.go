package infomaniakdav

import (
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// createdBody runs one create against a fake that accepts it and returns the object written.
func createdBody(t *testing.T, invoke func(capability.Handler, string) (any, error), create capability.Handler, args string) string {
	t.Helper()
	calls := serve(t, writeFake(t, func(*http.Request) (*http.Response, error) { return empty(201, "e1"), nil }))
	if _, err := invoke(create, args); err != nil {
		t.Fatalf("create = %v", err)
	}
	return writesOf(calls)[0].body
}

// keptAfterUpdate serves the created object, updates it, and checks that no line of it is lost.
func keptAfterUpdate(t *testing.T, invoke func(capability.Handler, string) (any, error), update capability.Handler,
	created, args string) {
	t.Helper()
	calls := serve(t, updateFake(t, created, "e1", func(*http.Request) (*http.Response, error) {
		return empty(204, "e2"), nil
	}))
	if _, err := invoke(update, args); err != nil {
		t.Fatalf("update = %v", err)
	}
	updated := writesOf(calls)[0].body
	for _, line := range strings.Split(created, "\r\n") {
		rewritten := strings.HasPrefix(line, "DTSTAMP") || strings.HasPrefix(line, "SEQUENCE")
		if !rewritten && !strings.Contains(updated, line) {
			t.Errorf("lost %q in\n%s", line, updated)
		}
	}
}

func TestEventCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	created := createdBody(t, invokeWrite, invokeEventsCreate, `{"calendar":"work","summary":"Review","start":"2026-03-10T09:00:00",`+
		`"end":"2026-03-10T10:00:00","timezone":"Europe/Zurich","description":"d","location":"l","status":"TENTATIVE",`+
		`"rrule":"FREQ=DAILY;COUNT=2","organizer":{"address":"bo@example.org"},"attendees":[{"address":"al@example.org"}],`+
		`"categories":["a"],"alarms":[{"trigger":"-PT15M"}],"url":"https://example.com/a","class":"PRIVATE","transp":"OPAQUE"}`)
	keptAfterUpdate(t, invokeWrite, invokeEventsUpdate, created,
		`{"calendar":"work","id":"x.ics","etag":"e1","summary":"Review","start":"2026-03-10T09:00:00"}`)
}

func TestContactCreatedThenUpdatedWithTheRequiredArgumentsLosesNothing(t *testing.T) {
	created := createdBody(t, invokeContactWrite, invokeContactsCreate, `{"addressbook":"main","name":"Ada","structured_name":{"family":"L"},`+
		`"emails":[{"value":"a@example.org","type":"work"}],"phones":[{"value":"1"}],"addresses":[{"street":"s"}],`+
		`"organization":"o","title":"t","birthday":"2000-01-02","note":"n","urls":["https://example.com"],`+
		`"nicknames":["x"],"categories":["y"]}`)
	keptAfterUpdate(t, invokeContactWrite, invokeContactsUpdate, created, `{"addressbook":"main","id":"ada.vcf","etag":"e1","name":"Ada"}`)
}
