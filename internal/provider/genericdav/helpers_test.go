package genericdav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/ratelimit"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The values are synthetic: no test reaches a real server.
const (
	userValue = "reader@example.org"
	passValue = "synthetic-password-for-tests-6b1f"
	userEnv   = "TEST_GENERICDAV_USER"
	passEnv   = "TEST_GENERICDAV_PASSWORD"
)

// reply is what a fake server answers to one path.
type reply struct {
	status   int
	body     string
	location string
}

// recorded is one request a fake server saw.
type recorded struct{ method, path, auth, ifMatch, ifNoneMatch, body string }

// fake is a TLS server on the loopback that answers by path and records what it saw.
type fake struct {
	*httptest.Server
	mu      sync.Mutex
	replies map[string]reply
	// etags sets the ETag header of an answer, keyed like replies; "METHOD *" answers any path.
	etags map[string]string
	seen  []recorded
}

// newFake starts a fake server and routes the package transport to it for the test.
func newFake(t *testing.T, replies map[string]reply) *fake {
	t.Helper()
	f := &fake{replies: replies}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.seen = append(f.seen, recorded{r.Method, r.URL.Path, r.Header.Get("Authorization"),
			r.Header.Get("If-Match"), r.Header.Get("If-None-Match"), string(body)})
		answer, ok := f.replies[r.Method+" "+r.URL.Path]
		if !ok {
			answer, ok = f.replies[r.URL.Path]
		}
		if !ok {
			answer, ok = f.replies[r.Method+" *"]
		}
		etag, tagged := f.etags[r.Method+" "+r.URL.Path]
		if !tagged {
			etag = f.etags[r.Method+" *"]
		}
		f.mu.Unlock()
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		if !ok {
			answer = reply{status: http.StatusNotFound}
		}
		if answer.location != "" {
			w.Header().Set("Location", answer.location)
		}
		w.WriteHeader(answer.status)
		_, _ = io.WriteString(w, answer.body)
	}))
	t.Cleanup(f.Close)
	return f
}

// useTransport lets the package talk to the fake servers' certificate.
func useTransport(t *testing.T, f *fake) {
	t.Helper()
	previous := transport
	transport = f.Client().Transport
	t.Cleanup(func() { transport = previous })
}

func (f *fake) requests() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recorded(nil), f.seen...)
}

func multistatus(entries ...string) string {
	return `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" ` +
		`xmlns:card="urn:ietf:params:xml:ns:carddav" xmlns:a="http://apple.com/ns/ical/">` +
		strings.Join(entries, "") + `</d:multistatus>`
}

func linkXML(href string, links ...string) string {
	return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop>` + strings.Join(links, "") +
		`</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

func prop(name, target string) string {
	return `<` + name + `><d:href>` + target + `</d:href></` + name + `>`
}

func collectionXML(href, kind, name string, components ...string) string {
	set := ""
	if len(components) > 0 {
		set = `<c:supported-calendar-component-set>`
		for _, c := range components {
			set += `<c:comp name="` + c + `"/>`
		}
		set += `</c:supported-calendar-component-set>`
	}
	return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop><d:displayname>` + name +
		`</d:displayname><d:resourcetype><d:collection/><` + kind + `/></d:resourcetype>` + set +
		`</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

func objectXML(href, etag, property, data string) string {
	return `<d:response><d:href>` + href + `</d:href><d:propstat><d:prop><d:getetag>"` + etag +
		`"</d:getetag><` + property + `><![CDATA[` + data + `]]></` + property + `></d:prop>` +
		`<d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

const (
	principalPath = "/dav/principals/reader/"
	calHome       = "/dav/calendars/reader/"
	bookHome      = "/dav/addressbooks/reader/"
)

// serverOf is a server with the whole discovery chain below /dav/, calendars and address books included.
func serverOf(extra map[string]reply) map[string]reply {
	replies := map[string]reply{
		"/dav/": {207, multistatus(linkXML("/dav/", prop("d:current-user-principal", principalPath))), ""},
		principalPath: {207, multistatus(linkXML(principalPath,
			prop("c:calendar-home-set", calHome), prop("card:addressbook-home-set", bookHome))), ""},
		calHome: {207, multistatus(
			collectionXML(calHome, "d:collection", "Home"),
			collectionXML(calHome+"work/", "c:calendar", "Work", "VEVENT"),
			collectionXML(calHome+"tasks/", "c:calendar", "Tasks", "VTODO"),
			collectionXML(calHome+"free/", "c:calendar", "Free")), ""},
		bookHome: {207, multistatus(
			collectionXML(bookHome, "d:collection", "Home"),
			collectionXML(bookHome+"main/", "card:addressbook", "Main")), ""},
	}
	for path, answer := range extra {
		replies[path] = answer
	}
	return replies
}

func resolved(baseURL string, targets ...string) *config.Resolved {
	return &config.Resolved{
		Name: "dav", Provider: Provider, BaseURL: baseURL, Credential: "dav", Targets: targets,
		Secrets: config.Credential{Type: config.CredentialTypeEnv,
			Values: map[string]string{roleUsername: userEnv, rolePassword: passEnv}},
	}
}

func resolver(red *redact.Redactor) *secret.Resolver {
	return secret.NewWith(func(name string) string {
		switch name {
		case userEnv:
			return userValue
		case passEnv:
			return passValue
		}
		return ""
	}, nil, nil, red)
}

// freeLimiter keeps the rate limiter of the test account from waiting.
func freeLimiter(t *testing.T, baseURL string) {
	t.Helper()
	origin, _, err := parseAddress(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(limiters.Replace(origin+"\x00"+userValue+"\x00"+passValue,
		ratelimit.New(0, time.Now, func(context.Context, time.Duration) error { return nil })))
}

func classOfErr(err error) provider.Class {
	var failure *provider.Error
	if errors.As(err, &failure) {
		return failure.Class
	}
	return ""
}
