package genericdav

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/dav"
)

func listCalendars(t *testing.T, baseURL string) (any, error) {
	t.Helper()
	freeLimiter(t, baseURL)
	return tools.CalendarsList(context.Background(), resolved(baseURL, "calendar/work", "calendar/tasks"),
		resolver(nil), nil, json.RawMessage(`{}`))
}

func listBooks(t *testing.T, baseURL string) (any, error) {
	t.Helper()
	freeLimiter(t, baseURL)
	return tools.AddressbooksList(context.Background(), resolved(baseURL, "addressbook/main"),
		resolver(nil), nil, json.RawMessage(`{}`))
}

func TestAddressWithPathFindsCalendarsAndBooks(t *testing.T) {
	f := newFake(t, serverOf(nil))
	useTransport(t, f)
	out, err := listCalendars(t, f.URL+"/dav/")
	if err != nil {
		t.Fatalf("calendars = %v", err)
	}
	if page := out.(*dav.CollectionsPage); page.Count != 2 || page.Collections[0].ID != "tasks" || page.Collections[1].ID != "work" {
		t.Errorf("calendars = %+v", page)
	}
	if out, err = listBooks(t, f.URL+"/dav/"); err != nil || out.(*dav.CollectionsPage).Count != 1 {
		t.Errorf("books = %+v, %v", out, err)
	}
	for _, r := range f.requests() {
		if r.auth == "" || r.method != "PROPFIND" {
			t.Errorf("request = %+v", r)
		}
	}
	if first := f.requests()[0]; first.path != "/dav/" {
		t.Errorf("discovery started at %q, want the address", first.path)
	}
}

func TestRootAddressOnlyFindsTheServer(t *testing.T) {
	replies := serverOf(map[string]reply{
		"/": {207, multistatus(linkXML("/", prop("d:current-user-principal", principalPath))), ""}})
	f := newFake(t, replies)
	useTransport(t, f)
	if _, err := listCalendars(t, f.URL); err != nil {
		t.Fatalf("calendars = %v", err)
	}
}

func TestWellKnownFollowsARedirectOnTheSameHost(t *testing.T) {
	replies := serverOf(map[string]reply{
		"/":                    {http.StatusNotFound, "", ""},
		"/.well-known/caldav":  {http.StatusMovedPermanently, "", "/dav/"},
		"/.well-known/carddav": {http.StatusPermanentRedirect, "", "/dav/"},
	})
	f := newFake(t, replies)
	useTransport(t, f)
	if _, err := listCalendars(t, f.URL); err != nil {
		t.Fatalf("calendars = %v", err)
	}
	if _, err := listBooks(t, f.URL); err != nil {
		t.Fatalf("books = %v", err)
	}
	for _, r := range f.requests() {
		if r.method != "PROPFIND" {
			t.Errorf("a redirect turned %s into another method", r.path)
		}
	}
}

func TestEveryAbsentAnswerFallsBackToWellKnown(t *testing.T) {
	for _, status := range []int{400, 403, 404, 405, 410, 501, 200} {
		replies := serverOf(map[string]reply{"/": {status, "<html>", ""},
			"/.well-known/caldav": {http.StatusFound, "", "/dav/"}})
		f := newFake(t, replies)
		useTransport(t, f)
		if _, err := listCalendars(t, f.URL); err != nil {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestRedirectToALoginPageFallsBackToWellKnown(t *testing.T) {
	for _, location := range []string{"/login?next=%2F", "/login", "/a%2Fb", ""} {
		f := newFake(t, serverOf(map[string]reply{"/": {http.StatusFound, "", location},
			"/login": {http.StatusOK, "<html>", ""}, "/.well-known/caldav": {http.StatusFound, "", "/dav/"}}))
		useTransport(t, f)
		if _, err := listCalendars(t, f.URL); err != nil {
			t.Errorf("location %q: %v", location, err)
		}
	}
}

func TestRedirectsThatLeaveTheServerStopBeforeAnyRequest(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("another server received a request")
	}))
	defer other.Close()
	otherTLS := newFake(t, serverOf(nil))
	for name, location := range map[string]string{
		"other host":  "https://localhost:" + portOf(otherTLS.URL) + "/dav/",
		"other port":  otherTLS.URL + "/dav/",
		"http":        other.URL + "/dav/",
		"scheme-less": "//" + strings.TrimPrefix(otherTLS.URL, "https://") + "/dav/",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, map[string]reply{"/": {http.StatusNotFound, "", ""},
				"/.well-known/caldav": {http.StatusFound, "", location}})
			useTransport(t, f)
			_, err := listCalendars(t, f.URL)
			if classOfErr(err) != provider.ClassForeignServer {
				t.Fatalf("err = %v, want the foreign server class", err)
			}
			if strings.Contains(err.Error(), "localhost") || strings.Contains(err.Error(), portOf(otherTLS.URL)) {
				t.Errorf("the message names the other server: %v", err)
			}
		})
	}
	if seen := otherTLS.requests(); len(seen) != 0 {
		t.Errorf("another server saw %v", seen)
	}
}

func portOf(url string) string { return url[strings.LastIndex(url, ":")+1:] }

func TestTooManyRedirectsEndDiscovery(t *testing.T) {
	f := newFake(t, map[string]reply{"/": {http.StatusFound, "", "/loop/"}, "/loop/": {http.StatusFound, "", "/"}})
	useTransport(t, f)
	_, err := listCalendars(t, f.URL)
	if classOfErr(err) != provider.ClassProviderError || !strings.Contains(err.Error(), "too many times") {
		t.Fatalf("err = %v", err)
	}
	if n := len(f.requests()); n != maxHops+1 {
		t.Errorf("requests = %d, want %d", n, maxHops+1)
	}
}

const maxHops = 5

func TestAddressOfAnotherServerInAnAnswerEndsTheCall(t *testing.T) {
	other := newFake(t, serverOf(nil))
	foreign := other.URL + "/dav/"
	cases := map[string]map[string]reply{
		"principal": {"/dav/": {207, multistatus(linkXML("/dav/", prop("d:current-user-principal", foreign))), ""}},
		"home set": {principalPath: {207, multistatus(linkXML(principalPath,
			prop("c:calendar-home-set", foreign))), ""}},
		"second home set": {principalPath: {207, multistatus(linkXML(principalPath,
			`<c:calendar-home-set><d:href>`+calHome+`</d:href><d:href>`+foreign+`</d:href></c:calendar-home-set>`)), ""}},
		"collection": {calHome: {207, multistatus(collectionXML(calHome, "d:collection", "Home"),
			collectionXML(foreign+"work/", "c:calendar", "Work")), ""}},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, serverOf(extra))
			useTransport(t, f)
			_, err := listCalendars(t, f.URL+"/dav/")
			if classOfErr(err) != provider.ClassForeignServer {
				t.Fatalf("err = %v, want the foreign server class", err)
			}
		})
	}
	if seen := other.requests(); len(seen) != 0 {
		t.Errorf("another server saw %v", seen)
	}
}

func TestSameServerSpelledOtherwiseIsTheSameServer(t *testing.T) {
	f := newFake(t, nil)
	host := strings.TrimPrefix(f.URL, "https://")
	f.replies = serverOf(map[string]reply{
		"/dav/": {207, multistatus(linkXML("/dav/", prop("d:current-user-principal",
			"HTTPS://"+strings.ToUpper(host)+principalPath))), ""}})
	useTransport(t, f)
	if _, err := listCalendars(t, f.URL+"/dav/"); err != nil {
		t.Fatalf("calendars = %v", err)
	}
}

func TestServerWithOnlyCalendarsOrOnlyContacts(t *testing.T) {
	onlyCal := serverOf(map[string]reply{principalPath: {207, multistatus(linkXML(principalPath,
		prop("c:calendar-home-set", calHome))), ""}})
	f := newFake(t, onlyCal)
	useTransport(t, f)
	if _, err := listCalendars(t, f.URL+"/dav/"); err != nil {
		t.Fatalf("calendars = %v", err)
	}
	_, err := listBooks(t, f.URL+"/dav/")
	if classOfErr(err) != provider.ClassNoService || !strings.Contains(err.Error(), "no address books") {
		t.Errorf("books = %v", err)
	}

	onlyBook := serverOf(map[string]reply{principalPath: {207, multistatus(linkXML(principalPath,
		prop("card:addressbook-home-set", bookHome))), ""}})
	g := newFake(t, onlyBook)
	useTransport(t, g)
	if _, err := listBooks(t, g.URL+"/dav/"); err != nil {
		t.Fatalf("books = %v", err)
	}
	_, err = listCalendars(t, g.URL+"/dav/")
	if classOfErr(err) != provider.ClassNoService || !strings.Contains(err.Error(), "no calendars") {
		t.Errorf("calendars = %v", err)
	}
}

func TestAddressWithoutAnyDavServiceIsNoService(t *testing.T) {
	f := newFake(t, map[string]reply{"/": {200, "<html>", ""}})
	useTransport(t, f)
	_, err := listCalendars(t, f.URL)
	if classOfErr(err) != provider.ClassNoService || !strings.Contains(err.Error(), "no calendar or contact service") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnauthorizedEndsDiscoveryAtOnce(t *testing.T) {
	for _, status := range []int{401, 429, 500, 502, 503} {
		f := newFake(t, map[string]reply{"/": {status, "body-of-the-server", ""}})
		useTransport(t, f)
		_, err := listCalendars(t, f.URL)
		want := map[int]provider.Class{401: provider.ClassAuth, 429: provider.ClassRateLimited,
			500: provider.ClassProviderError, 502: provider.ClassProviderError, 503: provider.ClassUnreachable}[status]
		if classOfErr(err) != want || strings.Contains(err.Error(), "body-of-the-server") {
			t.Errorf("status %d: err = %v", status, err)
		}
		if n := len(f.requests()); n != 1 {
			t.Errorf("status %d: %d requests, want 1", status, n)
		}
	}
}

func TestRedirectOutsideDiscoveryIsRefused(t *testing.T) {
	other := newFake(t, serverOf(nil))
	for _, status := range []int{301, 302, 307, 308} {
		f := newFake(t, serverOf(map[string]reply{"REPORT " + calHome + "work/": {status, "", other.URL + "/x"}}))
		useTransport(t, f)
		freeLimiter(t, f.URL+"/dav/")
		_, err := tools.EventsList(context.Background(), resolved(f.URL+"/dav/", "calendar/work"), resolver(nil), nil,
			json.RawMessage(`{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`))
		if classOfErr(err) != provider.ClassProviderError || !strings.Contains(err.Error(), "redirect") {
			t.Errorf("status %d: err = %v", status, err)
		}
	}
	if seen := other.requests(); len(seen) != 0 {
		t.Errorf("another server saw %v", seen)
	}
}

func TestConnectionTestClasses(t *testing.T) {
	both := []string{"calendar/work", "addressbook/main"}
	onlyCal := serverOf(map[string]reply{principalPath: {207, multistatus(linkXML(principalPath,
		prop("c:calendar-home-set", calHome))), ""}})
	cases := map[string]struct {
		replies map[string]reply
		path    string
		targets []string
		want    provider.Class
	}{
		"both kinds found":             {serverOf(nil), "/dav/", both, provider.ClassOK},
		"a bound kind is missing":      {onlyCal, "/dav/", both, provider.ClassNoService},
		"only the found kind is bound": {onlyCal, "/dav/", []string{"calendar/work"}, provider.ClassOK},
		"nothing at the address":       {map[string]reply{}, "/", both, provider.ClassNoService},
		"wrong password":               {map[string]reply{"/dav/": {401, "", ""}}, "/dav/", both, provider.ClassAuth},
		"foreign server": {serverOf(map[string]reply{"/dav/": {207, multistatus(linkXML("/dav/",
			prop("d:current-user-principal", "https://example.org/p/"))), ""}}), "/dav/", both, provider.ClassForeignServer},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, tc.replies)
			useTransport(t, f)
			freeLimiter(t, f.URL+tc.path)
			class, err := TestConnection(context.Background(), resolved(f.URL+tc.path, tc.targets...), resolver(nil), nil)
			if err != nil || class != tc.want {
				t.Errorf("class = %q, err = %v, want %q", class, err, tc.want)
			}
		})
	}
}

func TestConnectionTestReportsAnUntrustedCertificate(t *testing.T) {
	f := newFake(t, serverOf(nil))
	previous := transport
	transport = &http.Transport{}
	t.Cleanup(func() { transport = previous })
	freeLimiter(t, f.URL+"/dav/")
	class, err := TestConnection(context.Background(), resolved(f.URL+"/dav/", "calendar/work"), resolver(nil), nil)
	if err != nil || class != provider.ClassTLS {
		t.Errorf("class = %q, err = %v", class, err)
	}
}

func TestConnectionTestWithAnUnreachableServer(t *testing.T) {
	f := newFake(t, nil)
	url := f.URL
	f.Close()
	freeLimiter(t, url)
	previous := transport
	transport = f.Client().Transport
	t.Cleanup(func() { transport = previous })
	class, err := TestConnection(context.Background(), resolved(url, "calendar/work"), resolver(nil), nil)
	if err != nil || class != provider.ClassUnreachable {
		t.Errorf("class = %q, err = %v", class, err)
	}
}
