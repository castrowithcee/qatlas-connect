package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const panicMarker = "PANICMARKER7f3a"

type panicOnRead struct{}

func (panicOnRead) Read([]byte) (int, error) { panic(panicMarker) }
func (panicOnRead) Close() error             { return nil }

type panicOnClose struct{ io.Reader }

func (panicOnClose) Close() error { panic(panicMarker) }

func discardBody(_ http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }

// net/http reads and closes a body in goroutines of its own, over HTTP/1 and HTTP/2 alike.
func TestAPanickingBodyFailsOnlyItsRequest(t *testing.T) {
	for name, http2 := range map[string]bool{"HTTP/1": false, "HTTP/2": true} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewUnstartedServer(http.HandlerFunc(discardBody))
			server.EnableHTTP2 = http2
			server.StartTLS()
			defer server.Close()
			for name, body := range map[string]io.ReadCloser{
				"read": panicOnRead{}, "close": panicOnClose{strings.NewReader("x")},
			} {
				ctx, panicked := WatchBodies(context.Background())
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, body)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := server.Client().Do(guardBody(req))
				if err == nil {
					resp.Body.Close()
				}
				if name == "read" && !errors.Is(err, ErrPanicked) || err != nil && strings.Contains(err.Error(), panicMarker) {
					t.Errorf("%s: error = %v, want ErrPanicked without the text of the panic", name, err)
				}
				// Over HTTP/2 the body may be closed only after the answer.
				for deadline := time.Now().Add(5 * time.Second); !panicked() && time.Now().Before(deadline); {
					time.Sleep(time.Millisecond)
				}
				if !panicked() {
					t.Errorf("%s: the panic was not reported to the call", name)
				}
			}
			resp, err := server.Client().Post(server.URL, "text/plain", strings.NewReader("x"))
			if err != nil {
				t.Fatalf("the next request failed: %v", err)
			}
			resp.Body.Close()
		})
	}
}

func TestEveryBodyOfTheTrustTransportIsGuarded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(discardBody))
	defer server.Close()
	for _, sealed := range []bool{false, true} {
		_, err := NoRedirectClient(5*time.Second, nil, Trust{Sealed: sealed}).Post(server.URL, "text/plain", panicOnRead{})
		if !errors.Is(err, ErrPanicked) {
			t.Errorf("sealed %t: error = %v, want ErrPanicked", sealed, err)
		}
	}
}

func TestGuardBodyCoversTheRepeatedBody(t *testing.T) {
	request := func(getBody func() (io.ReadCloser, error)) *http.Request {
		return &http.Request{Body: io.NopCloser(strings.NewReader("x")), GetBody: getBody}
	}
	guarded := guardBody(request(func() (io.ReadCloser, error) { return panicOnRead{}, nil }))
	body, err := guarded.GetBody()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := body.Read(make([]byte, 1)); !errors.Is(err, ErrPanicked) {
		t.Errorf("Read() = %v, want ErrPanicked", err)
	}
	if _, err := guarded.GetBody(); !errors.Is(err, ErrPanicked) {
		t.Errorf("GetBody() after a panic = %v, want no further body", err)
	}
	guarded = guardBody(request(func() (io.ReadCloser, error) { panic(panicMarker) }))
	if _, err := guarded.GetBody(); !errors.Is(err, ErrPanicked) {
		t.Errorf("a panicking GetBody() = %v, want ErrPanicked", err)
	}
	guarded = guardBody(request(func() (io.ReadCloser, error) { return http.NoBody, nil }))
	if body, err := guarded.GetBody(); err != nil || body != http.NoBody {
		t.Errorf("GetBody() = %v, %v, want http.NoBody itself", body, err)
	}
	for _, body := range []io.ReadCloser{nil, http.NoBody} {
		if req := (&http.Request{Body: body}); guardBody(req) != req {
			t.Errorf("a request with the body %v was changed", body)
		}
	}
}

// A panic while a token is renewed ends only the call that renews: one that waits for the grant and a later
// one obtain the token themselves.
func TestTokenCacheSurvivesAPanickingGrant(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(discardBody))
	defer server.Close()
	grants := map[string]func(context.Context) (Token, error){
		"in the grant": func(context.Context) (Token, error) { panic(panicMarker) },
		"in the body of its request": func(ctx context.Context) (Token, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, panicOnRead{})
			if err != nil {
				return Token{}, err
			}
			_, err = NoRedirectClient(5*time.Second, nil, Trust{}).Do(req)
			return Token{}, Transport("access token", "the token endpoint", err)
		},
	}
	for name, grant := range grants {
		t.Run(name, func(t *testing.T) {
			cache, key := NewTokenCache(time.Now), tokenKey{credentialID: "c"}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			get := func(fetch func(context.Context) (Token, error)) (token Token, err error) {
				defer func() {
					if recover() != nil {
						err = ErrPanicked
					}
				}()
				watched, _ := WatchBodies(ctx)
				return cache.get(watched, key, "", "", fetch)
			}
			good := func(context.Context) (Token, error) {
				return Token{Access: "synthetic-access", Expiry: time.Now().Add(time.Hour)}, nil
			}
			started, release, waited := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			crashed := make(chan error, 1)
			go func() {
				_, err := get(func(ctx context.Context) (Token, error) {
					close(started)
					<-release
					return grant(ctx)
				})
				crashed <- err
			}()
			<-started
			go func() {
				_, err := get(good)
				waited <- err
			}()
			time.Sleep(20 * time.Millisecond) // lets the second call reach the wait
			close(release)
			if err := <-crashed; err == nil {
				t.Error("the call that panicked succeeded")
			}
			if err := <-waited; err != nil {
				t.Errorf("the waiting call failed: %v", err)
			}
			if token, err := get(good); err != nil || token.Access == "" {
				t.Errorf("the next call = %+v, %v, want a token", token, err)
			}
		})
	}
}
