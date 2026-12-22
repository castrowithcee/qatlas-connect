package web

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// Cookies do not tell ports apart. Two runs coupled by one browser must both stay usable, and another
// service on the loopback address must not be sent the session cookie.
func TestSessionCookieStaysWithItsOwnRun(t *testing.T) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	get := func(target string) int {
		t.Helper()
		resp, err := client.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}

	var overviews []string
	for range 2 {
		s, err := New(func(*config.Config) Overview { return Overview{} }, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		t.Cleanup(func() { cancel(); <-done })
		get(s.URL())
		link, err := url.Parse(s.URL())
		if err != nil {
			t.Fatal(err)
		}
		link.RawQuery = ""
		overviews = append(overviews, link.String())
	}
	for i, overview := range overviews {
		if status := get(overview); status != http.StatusOK {
			t.Errorf("run %d: overview = %d after both were coupled, want 200", i+1, status)
		}
	}

	var received []*http.Cookie
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received = append(received, r.Cookies()...)
	}))
	defer other.Close()
	get(other.URL + "/")
	get(other.URL + "/static/style.css")
	if len(received) != 0 {
		t.Errorf("another service on the loopback address received %d cookies", len(received))
	}
}
