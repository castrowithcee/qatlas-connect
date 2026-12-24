package web

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// temporaryWorld is a server over the approved connection "shelf-conn" of an encrypted vault, with a clock.
type temporaryWorld struct {
	t      *testing.T
	s      *Server
	store  *config.Store
	v      *vault.Vault
	cookie *http.Cookie
	csrf   string
	now    time.Time
}

func newTemporaryWorld(t *testing.T) *temporaryWorld {
	s, store, v := newApprovalWebFixture(t)
	w := &temporaryWorld{t: t, s: s, store: store, v: v, now: time.Now().Truncate(time.Second)}
	s.now = func() time.Time { return w.now }
	s.svc = s.svc.WithRequests(manage.RequestSource{Now: s.now})
	w.cookie, w.csrf = coupleAndApprove(t, s, v)
	if _, err := approval.Approve(w.load(), v, nil); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *temporaryWorld) load() *config.Config {
	w.t.Helper()
	cfg, err := w.store.Load()
	if err != nil {
		w.t.Fatal(err)
	}
	return cfg
}

func (w *temporaryWorld) page(path string) string {
	w.t.Helper()
	rec := w.s.request(w.t, http.MethodGet, path, w.s.addr, w.cookie, nil)
	if rec.Code != http.StatusOK {
		w.t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// submit posts one form of the section as the page shows it and returns the page that follows.
func (w *temporaryWorld) submit(action, tool, choice, custom string) string {
	w.t.Helper()
	form := url.Values{"cfgver": {extractHiddenValue(w.t, w.page("/connections/shelf-conn"), "cfgver")},
		"action": {action}, "tool": {tool}, "for": {choice}, "custom": {custom}}
	rec := w.s.postForm(w.t, "/connections/shelf-conn/temporary", w.s.addr, w.cookie, "http://"+w.s.addr, w.csrf, form)
	if rec.Code != http.StatusSeeOther {
		return rec.Body.String()
	}
	return w.page(rec.Header().Get("Location"))
}

func (w *temporaryWorld) open() bool {
	w.t.Helper()
	report, err := approval.Pending(w.load(), w.v)
	if err != nil {
		w.t.Fatal(err)
	}
	return slices.ContainsFunc(report.Open, func(c approval.Change) bool { return c.Connection == "shelf-conn" })
}

func (w *temporaryWorld) wantEntry(tool string, span time.Duration) string {
	w.t.Helper()
	want := []config.TemporaryTool{{Tool: tool, Until: config.FormatActiveUntil(w.now.Add(span))}}
	if got := w.load().Connections["shelf-conn"].TemporaryTools; !slices.Equal(got, want) {
		w.t.Fatalf("temporary tools = %v, want %v", got, want)
	}
	return approval.ActiveUntilText(want[0].Until)
}

// wantSettled checks that page holds every part and that the connection waits for no approval.
func (w *temporaryWorld) wantSettled(page string, parts ...string) {
	w.t.Helper()
	for _, part := range parts {
		if !strings.Contains(page, part) {
			w.t.Fatalf("the page lacks %q:\n%s", part, page)
		}
	}
	if w.open() {
		w.t.Fatal("the connection waits for an approval")
	}
}

func TestAToolIsOfferedExtendedAndEndedOnThePageOfItsConnection(t *testing.T) {
	w := newTemporaryWorld(t)
	page := w.page("/connections/shelf-conn")
	if !strings.Contains(page, `<option value="book.create">`) || strings.Contains(page, `<option value="book.read"`) ||
		strings.Contains(page, `<option value="book.admin"`) {
		t.Fatalf("the page offers other tools than those it can release:\n%s", page)
	}

	page = w.submit("offer", "book.create", "30m", "")
	until := w.wantEntry("book.create", 30*time.Minute)
	w.wantSettled(page, "Saved: book.create until "+until+"; approved", "for a limited time: book.create until "+until, "<td>"+until+"</td>")
	w.wantSettled(w.page("/"), "by effect; for a limited time: book.create until "+until, `/connections/shelf-conn">shelf-conn</a>`)

	page = w.submit("offer", "book.create", "10m", "2h30m")
	w.wantSettled(page, w.wantEntry("book.create", 150*time.Minute))

	page = w.submit("end", "book.create", "10m", "")
	w.wantSettled(page, "Ended: book.create; approved", `<option value="book.create">`)
	if got := w.load().Connections["shelf-conn"].TemporaryTools; got != nil {
		t.Fatalf("after ending: %v", got)
	}
}

// Once its end has passed, a page neither shows the tool as offered nor keeps it from being offered again.
func TestAnExpiredToolLeavesThePages(t *testing.T) {
	w := newTemporaryWorld(t)
	w.submit("offer", "book.create", "10m", "")
	w.now = w.now.Add(10 * time.Minute)
	page := w.page("/connections/shelf-conn")
	if strings.Contains(page+w.page("/"), "for a limited time: ") || !strings.Contains(page, `<option value="book.create">`) || w.open() {
		t.Fatalf("page:\n%s", page)
	}
}

func TestARefusedTemporaryToolChangesNothing(t *testing.T) {
	w := newTemporaryWorld(t)
	for _, tc := range [][5]string{
		{"offer", "book.create", "10m", "tomorrow", "is not a duration"},
		{"offer", "book.create", "unlimited", "", "is not a duration"},
		{"offer", "book.read", "10m", "", "without an end already"},
		{"offer", "book.admin", "10m", "", "targets"},
		{"end", "book.create", "10m", "", "no temporary tool"},
		{"", "book.create", "10m", "", "unknown action"},
	} {
		if page := w.submit(tc[0], tc[1], tc[2], tc[3]); !strings.Contains(page, tc[4]) {
			t.Errorf("%v: want %q in\n%s", tc[:4], tc[4], page)
		}
	}
	if page := w.submit("offer", "book.create", "4h", "tomorrow"); !strings.Contains(page, `value="book.create" selected`) ||
		!strings.Contains(page, `value="4h" selected`) || !strings.Contains(page, `value="tomorrow"`) {
		t.Errorf("a refused form loses what was typed:\n%s", page)
	}

	shown := extractHiddenValue(t, w.page("/connections/shelf-conn"), "cfgver")
	form := url.Values{"cfgver": {"stale"}, "action": {"offer"}, "tool": {"book.create"}, "for": {"10m"}}
	post := func(csrf string) int {
		return w.s.postForm(t, "/connections/shelf-conn/temporary", w.s.addr, w.cookie, "http://"+w.s.addr, csrf, form).Code
	}
	if code := post(w.csrf); code != http.StatusOK {
		t.Errorf("a stale page = %d", code)
	}
	form.Set("cfgver", shown)
	if code := post("wrong"); code != http.StatusForbidden {
		t.Errorf("a wrong CSRF value = %d", code)
	}
	w.s.admin.End()
	if code := post(w.csrf); code != http.StatusForbidden {
		t.Errorf("without an admin approval = %d", code)
	}
	if got := w.load().Connections["shelf-conn"].TemporaryTools; got != nil {
		t.Errorf("a refused form saved %v", got)
	}
}

// An entry that came into the file another way shows on the page, but no save here approves it.
func TestTheSectionNeverApprovesAnEntryFromTheFile(t *testing.T) {
	w := newTemporaryWorld(t)
	cfg := w.load()
	conn := cfg.Connections["shelf-conn"]
	conn.Effects = []config.Effect{}
	conn.TemporaryTools = []config.TemporaryTool{{Tool: "book.shelf.*", Until: config.FormatActiveUntil(w.now.Add(time.Hour))}}
	cfg.Connections["shelf-conn"] = conn
	if err := w.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if page := w.page("/connections/shelf-conn"); !strings.Contains(page, "<td>book.shelf.* (prefix, tools today: 2)</td>") ||
		strings.Contains(page, `<option value="book.shelf.get">`) {
		t.Errorf("the page does not show the prefix as what offers its tools:\n%s", page)
	}
	for _, action := range [][2]string{{"offer", "book.create"}, {"offer", "book.shelf.*"}, {"end", "book.create"}} {
		if page := w.submit(action[0], action[1], "10m", ""); !strings.Contains(page, "stays open: ") || !w.open() {
			t.Errorf("%v: open = %v\n%s", action, w.open(), page)
		}
	}
}
