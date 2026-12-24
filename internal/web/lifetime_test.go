package web

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// heldStore is a keyring whose writes wait until release is closed.
type heldStore struct {
	*secret.MemoryStore
	entered, release chan struct{}
}

func (h heldStore) Set(key, value string) error {
	select {
	case h.entered <- struct{}{}:
	default:
	}
	<-h.release
	return h.MemoryStore.Set(key, value)
}

// newHeldServer returns a server over a heldStore, and what is closed once its one request was handled: closing
// the server does not end a handler, which still writes below the directory of the test.
func newHeldServer(t *testing.T) (*Server, *config.Store, heldStore, <-chan struct{}) {
	t.Helper()
	s, store, mem, _ := newCredentialTestServer(t, nil)
	held := heldStore{mem, make(chan struct{}, 1), make(chan struct{})}
	red := &redact.Redactor{}
	s.secrets = secret.NewWith(func(string) string { return "" }, held, nil, red)
	s.svc = manage.New(store, s.secrets, connlog.SurfaceWeb, red)
	next, handled := s.http.Handler, make(chan struct{})
	s.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handled)
		next.ServeHTTP(w, r)
	})
	return s, store, held, handled
}

// postCredential sends the form of a new keyring credential over a real connection.
func postCredential(t *testing.T, s *Server, cookie *http.Cookie, csrf, cfgver string) (*http.Response, error) {
	t.Helper()
	form := url.Values{
		"csrf": {csrf}, "provider": {"wiki"}, "name": {"wiki-reader"}, "storage": {"keyring"}, "cfgver": {cfgver},
		"secret_token-id": {canarySecretID}, "secret_token-secret": {canarySecretValue},
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+s.addr+s.path("/credentials/new"), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+s.addr)
	req.AddCookie(cookie)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(req)
}

// Stopping while a save is held between the secret and the configuration waits for it, but no longer than
// saveWait.
func TestStoppingWaitsForASaveInFlight(t *testing.T) {
	for _, tt := range []struct {
		name string
		wait time.Duration
		held bool
	}{{"the save ends in time", 30 * time.Second, false}, {"the save never ends", 50 * time.Millisecond, true}} {
		t.Run(tt.name, func(t *testing.T) {
			old := saveWait
			saveWait = tt.wait
			t.Cleanup(func() { saveWait = old })
			s, store, held, handled := newHeldServer(t)
			cookie, csrf := coupleAndApprove(t, s, nil)
			page := s.request(t, http.MethodGet, "/credentials/new?provider=wiki", s.addr, cookie, nil).Body.String()
			cfgver := extractHiddenValue(t, page, "cfgver")

			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- s.Run(ctx) }()
			status := make(chan int, 1)
			go func() {
				resp, err := postCredential(t, s, cookie, csrf, cfgver)
				if err != nil {
					status <- 0
					return
				}
				_ = resp.Body.Close()
				status <- resp.StatusCode
			}()
			<-held.entered
			cancel()
			if tt.held {
				<-done
				close(held.release)
				<-handled
				<-status
				return
			}
			select {
			case <-done:
				t.Fatal("Run returned while the save was held")
			case <-time.After(100 * time.Millisecond):
			}
			close(held.release)
			if err := <-done; err != nil {
				t.Fatalf("Run() = %v", err)
			}
			cfg, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := cfg.Credentials["wiki-reader"]; !ok {
				t.Error("Run returned before the configuration was saved")
			}
			if got := <-status; got != http.StatusSeeOther {
				t.Errorf("status = %d, want the answer of the save", got)
			}
		})
	}
}

// shortReadLimits shortens the read limits of the servers built during t.
func shortReadLimits(t *testing.T) {
	t.Helper()
	oldHeader, oldRead := readHeaderTimeout, readTimeout
	readHeaderTimeout, readTimeout = 100*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { readHeaderTimeout, readTimeout = oldHeader, oldRead })
}

func serve(t *testing.T, s *Server) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
}

func TestAConnectionWithoutACompleteRequestIsClosed(t *testing.T) {
	shortReadLimits(t)
	s, _, _, _ := newCredentialTestServer(t, nil)
	serve(t, s)
	for name, start := range map[string]string{
		"nothing":   "",
		"no header": "GET / HTTP/1.1\r\nHost: " + s.addr + "\r\n",
		"no body":   "POST / HTTP/1.1\r\nHost: " + s.addr + "\r\nContent-Length: 10\r\n\r\nabc",
	} {
		conn, err := net.Dial("tcp", s.addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, start)
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.ReadAll(conn); err != nil {
			t.Errorf("%s: the connection stays open: %v", name, err)
		}
		_ = conn.Close()
	}
}

// A handler that works longer than the read limit, such as a connection test, keeps its request.
func TestTheReadLimitDoesNotCancelAWorkingHandler(t *testing.T) {
	shortReadLimits(t)
	s, _, _, _ := newCredentialTestServer(t, nil)
	cookie, csrf := coupleAndApprove(t, s, nil)
	work := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			w.WriteHeader(http.StatusTeapot)
		case <-time.After(3 * readTimeout):
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", work)
	mux.HandleFunc("POST /", s.withSessionGuard(work))
	s.http.Handler = withoutReadDeadline(mux)
	serve(t, s)

	resp, err := http.Get("http://" + s.addr + "/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("GET = %v, %v, want the handler to finish", resp, err)
	}
	resp, err = postCredential(t, s, cookie, csrf, "")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("POST = %v, %v, want the handler to finish", resp, err)
	}
}
