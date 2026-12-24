package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var noticeParam = regexp.MustCompile(`[?&]` + noticeKey + `=[^&]*$`)

// savedLocation is where rec redirects to, without the id of a notice.
func savedLocation(rec *httptest.ResponseRecorder) string {
	return noticeParam.ReplaceAllString(rec.Header().Get("Location"), "")
}

// Two saves whose pages load in any order each show their own notice exactly once, and another page of the
// session shows and spends neither.
func TestEachTabShowsItsOwnNoticeOnce(t *testing.T) {
	s, cookie, _ := coupledServer(t, nil, 0)
	saved := func(text string) string {
		rec := httptest.NewRecorder()
		s.redirectWithNotice(rec, httptest.NewRequest(http.MethodPost, "/", nil), "/", text)
		location := rec.Header().Get("Location")
		if strings.Contains(location, text) {
			t.Errorf("location = %q carries the notice", location)
		}
		return location
	}
	show := func(target string) string {
		return s.request(t, http.MethodGet, target, s.addr, cookie, nil).Body.String()
	}
	first, second := saved("first-save"), saved("second-save")
	for _, step := range []struct {
		target      string
		want, other string
	}{
		{s.path("/"), "", "-save"},
		{s.path("/?notice=unknown"), "", "-save"},
		{second, "second-save", "first-save"},
		{first, "first-save", "second-save"},
		{first, "", "-save"},
		{second, "", "-save"},
	} {
		if body := show(step.target); !strings.Contains(body, step.want) || strings.Contains(body, step.other) {
			t.Errorf("%s shows the wrong notice, want %q alone", step.target, step.want)
		}
	}
}

func TestWaitingNoticesAreBounded(t *testing.T) {
	s := newTestServer(t)
	for i := range maxNotices + 3 {
		s.redirectWithNotice(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), "/", fmt.Sprint(i))
	}
	if len(s.notices) != maxNotices || s.notices[0].text != "3" {
		t.Errorf("%d notices wait, the oldest is %q", len(s.notices), s.notices[0].text)
	}
}
