package web

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Outside the run path there is no session and no effect, whatever cookie comes along, and no answer names
// the path.
func TestRoutesWithoutTheRunPathAnswerNothing(t *testing.T) {
	s, cookie, csrf := coupledServer(t, nil, defaultTestAdminTimeout)
	send := func(method, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(url.Values{"csrf": {csrf}}.Encode()))
		req.Host = s.addr
		req.Header.Set("Origin", "http://"+s.addr)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		s.mux().ServeHTTP(rec, req)
		return rec
	}
	routes := map[string][]string{
		http.MethodGet: {"/", "/start", stylesheetPath, scriptPrefix + "target-dialog.js", "/credentials/new",
			"/credentials/new/payload", "/credentials/a", "/credentials/a/rename", "/connections/new",
			"/connections/new/review", "/connections/a", "/connections/a/rename", findingPlanPath,
			"/services/github-cloud/certificates"},
		http.MethodPost: {"/", "/admin", "/credentials/new", "/credentials/new/payload", "/credentials/a/payload",
			"/credentials/a/role", "/credentials/a/consent", "/credentials/a/revoke", "/credentials/a/rename",
			"/connections/new/review", "/connections/a/forward", "/connections/a/rename", "/connections/a/test",
			targetListPath, targetResolvePath, findingRunPath, "/services/github-cloud/certificates"},
	}
	for method, targets := range routes {
		for _, target := range targets {
			rec := send(method, target)
			if rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" ||
				rec.Header().Get("Set-Cookie") != "" || strings.Contains(rec.Body.String(), s.base) {
				t.Errorf("%s %s = %d %v %q, want a plain 404", method, target, rec.Code, rec.Header(), rec.Body.String())
			}
		}
	}

	fresh := newTestServer(t)
	rec := fresh.requestOutside(http.MethodGet, "/?token="+fresh.token)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Set-Cookie") != "" || fresh.sessionSet {
		t.Errorf("token outside the run path = %d, coupled %t, want no effect", rec.Code, fresh.sessionSet)
	}
}

func (s *Server) requestOutside(method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	req.Host = s.addr
	rec := httptest.NewRecorder()
	s.mux().ServeHTTP(rec, req)
	return rec
}

func TestRunPathIsItsOwnValue(t *testing.T) {
	s, cookie, csrf := coupledServer(t, nil, defaultTestAdminTimeout)
	other := newTestServer(t)
	value := strings.TrimPrefix(s.base, "/")
	if len(value) < 22 || s.base == other.base {
		t.Fatalf("run paths %q and %q, want at least 128 random bits each", s.base, other.base)
	}
	for _, secret := range []string{s.token, cookie.Value, csrf} {
		if strings.Contains(secret, value) || strings.Contains(value, secret) {
			t.Fatal("the run path repeats another value of the run")
		}
	}
}

var linkAttribute = regexp.MustCompile(`\s(?:href|action|src|data-[a-z-]*url)="([^"]*)"`)

// Every link, form, script and redirect of the pages reached from the overview stays below the run path.
func TestServedPagesLinkBelowTheRunPath(t *testing.T) {
	s, _, v := newApprovalWebFixture(t)
	cookie, csrf := coupleAndApprove(t, s, v)
	created := s.postForm(t, "/connections/new/review", s.addr, cookie, "http://"+s.addr, csrf, createBookConnForm(t, s, cookie))
	queue := []string{s.path("/"), created.Header().Get("Location"), s.path("/connections/new?provider=book"),
		s.path("/credentials/new?provider=book"), s.path("/credentials/new/payload")}
	seen := map[string]bool{}
	for len(queue) > 0 {
		target := queue[0]
		queue = queue[1:]
		if !strings.HasPrefix(target, s.path("/")) {
			t.Errorf("link %q leaves the run path", target)
			continue
		}
		target, _, _ = strings.Cut(target, "#")
		if seen[target] {
			continue
		}
		seen[target] = true
		rec := s.requestWith(cookie, target)
		if location := rec.Header().Get("Location"); location != "" {
			queue = append(queue, location)
		}
		for _, m := range linkAttribute.FindAllStringSubmatch(rec.Body.String(), -1) {
			queue = append(queue, html.UnescapeString(m[1]))
		}
	}
	for _, want := range []string{"/credentials/book-reader", "/connections/book-conn", stylesheetPath} {
		if !seen[s.path(want)] {
			t.Errorf("the walk never reached %s", want)
		}
	}
}

func (s *Server) requestWith(cookie *http.Cookie, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Host = s.addr
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.mux().ServeHTTP(rec, req)
	return rec
}

// The pages a walk does not reach are covered by their source: a link is written with path, a redirect with
// redirect. The one address of another origin is the consent page of a provider, which gets no referrer.
func TestSourcesLinkThroughTheRunPath(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, "static/target-dialog.js")
	links := regexp.MustCompile(`(?:(?:href|action|src|data-[a-z-]*url)="|href: ")[^\n]{0,10}`)
	allowed := regexp.MustCompile(`="(\{\{path |\{\{\.Link\}\}|%\[1\]s)`)
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range links.FindAllString(string(src), -1) {
			if !allowed.MatchString(link) {
				t.Errorf("%s: link %q does not go through path", file, link)
			}
		}
		if file != "runpath.go" && strings.Contains(string(src), "http.Redirect(") {
			t.Errorf("%s: redirects without redirect", file)
		}
		if strings.Contains(string(src), `href="{{.Link}}"`) && !strings.Contains(string(src), `href="{{.Link}}" rel="noreferrer"`) {
			t.Errorf("%s: the link to the provider may carry a referrer", file)
		}
	}
}
