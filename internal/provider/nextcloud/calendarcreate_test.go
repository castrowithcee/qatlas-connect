package nextcloud

import (
	"encoding/xml"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

const calendarCreateTool = "nextcloud.calendar.calendars.create"

func TestCalendarsCreateSendsTheOptionsInOneRequest(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) { return status(http.StatusCreated), nil })
	args := `{"name":"Plan","description":"<a> & \"b\"","timezone":"Europe/Zurich","order":0,` +
		`"transparency":"transparent","default_alarm_timed":-900,"default_alarm_all_day":32400,` +
		`"disable_alarm_notifications":false}`
	if _, err := manage(t, []string{"calendar"}, calendarCreateTool, args, true); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].method != methodMkcalendar {
		t.Fatalf("calls = %+v", *calls)
	}
	body := (*calls)[0].body
	const nc = ` xmlns:nc="http://nextcloud.com/ns">`
	for _, want := range []string{
		`<c:calendar-description>&lt;a&gt; &amp; &#34;b&#34;</c:calendar-description>`,
		`<c:calendar-timezone>BEGIN:VCALENDAR&#xD;&#xA;`, `TZID:Europe/Zurich&#xD;&#xA;`,
		`<a:calendar-order>0</a:calendar-order>`,
		`<c:schedule-calendar-transp><c:transparent/></c:schedule-calendar-transp>`,
		`<nc:default-alarm-part-day` + nc + `-900</nc:default-alarm-part-day>`,
		`<nc:default-alarm-full-day` + nc + `32400</nc:default-alarm-full-day>`,
		`<nc:disable-alarm-notifications` + nc + `0</nc:disable-alarm-notifications>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q: %s", want, body)
		}
	}
	if err := xml.Unmarshal([]byte(body), new(struct{})); err != nil {
		t.Errorf("body is not XML: %v", err)
	}
}

func TestCalendarsCreateRefusesBadOptionsBeforeAnyRequest(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) { return nil, errors.New("no request expected") })
	for _, option := range []string{
		`"description":"  "`, `"description":"a\u0007"`, `"description":"` + strings.Repeat("d", 1025) + `"`,
		`"timezone":"Europe/Nowhere"`, `"timezone":"<tz>"`, `"order":-1`, `"order":1.5`, `"transparency":"free"`,
		`"default_alarm_timed":31622401`, `"default_alarm_all_day":-31622401`, `"disable_alarm_notifications":"true"`,
	} {
		if _, err := manage(t, []string{"calendar"}, calendarCreateTool, `{"name":"X",`+option+`}`, true); !errors.As(err, new(*application.InvalidRequestError)) {
			t.Errorf("%s: accepted", option)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("requests = %d, want none", len(*calls))
	}
}

func TestAddressbooksCreateSendsTheEscapedDescription(t *testing.T) {
	calls := serve(t, func(*http.Request) (*http.Response, error) { return status(http.StatusCreated), nil })
	for _, args := range []string{`{"name":"X"}`, `{"name":"X","description":"<a> & b"}`} {
		if _, err := manageBooks(t, []string{"addressbook"}, addressbooksCreate.ID, args, true); err != nil {
			t.Fatal(err)
		}
	}
	const element = `<card:addressbook-description>&lt;a&gt; &amp; b</card:addressbook-description>`
	if len(*calls) != 2 || strings.Contains((*calls)[0].body, "addressbook-description") ||
		!strings.Contains((*calls)[1].body, element) {
		t.Errorf("calls = %+v", *calls)
	}
}
