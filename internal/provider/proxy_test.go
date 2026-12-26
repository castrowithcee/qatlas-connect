package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"golang.org/x/net/http/httpproxy"
)

// The settings of a call decide alone which proxy its requests take, also where they name none; those of the
// environment of this process do not count for it.
func TestCallProxyReplacesTheEnvironment(t *testing.T) {
	onSystem(t, "linux")
	previous := envProxy
	envProxy = func(*http.Request) (*url.URL, error) { return url.Parse("http://environment.example.invalid") }
	t.Cleanup(func() { envProxy = previous })
	settings := httpproxy.Config{HTTPSProxy: "http://secure.example.invalid:1", HTTPProxy: "plain.example.invalid:2",
		NoProxy: "internal.example.invalid"}
	for _, tc := range []struct {
		name     string
		settings httpproxy.Config
		sealed   bool
		target   string
		want     string
	}{
		{"https", settings, true, "https://wiki.example.invalid/", "http://secure.example.invalid:1"},
		{"https without a vault secret", settings, false, "https://wiki.example.invalid/", "http://secure.example.invalid:1"},
		{"http with a vault secret", settings, true, "http://wiki.example.invalid/", ""},
		{"http without one", settings, false, "http://wiki.example.invalid/", "http://plain.example.invalid:2"},
		{"NO_PROXY", settings, true, "https://wiki.internal.example.invalid/", ""},
		{"NO_PROXY over http", settings, false, "http://internal.example.invalid/", ""},
		{"no proxy", httpproxy.Config{}, false, "https://wiki.example.invalid/", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		req = req.WithContext(WithProxy(context.Background(), tc.settings))
		got, err := proxyFor(req, tc.sealed)
		if err != nil || got != nil && got.String() != tc.want || got == nil && tc.want != "" {
			t.Errorf("%s: proxy = %v, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}

// A request of a call with proxy settings of its own never takes Go's default transport, whatever it carries,
// and every other one takes the transport it always took.
func TestCallProxyKeepsOffTheDefaultTransport(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://wiki.example.invalid/", nil)
	if rt, err := transportFor(req, false, nil); err != nil || rt != http.DefaultTransport {
		t.Errorf("without settings of its own = %v, %v, want the default transport", rt, err)
	}
	for _, sealed := range []bool{true, false} {
		own := req.WithContext(WithProxy(context.Background(), httpproxy.Config{}))
		if rt, err := transportFor(own, sealed, nil); err != nil || rt == http.DefaultTransport {
			t.Errorf("sealed %t = %v, %v, want a transport of its own", sealed, rt, err)
		}
	}
}

// Any number of proxies leaves a bounded number of transports, and one in use stays.
func TestKeptTransportsAreBounded(t *testing.T) {
	target := &url.URL{Scheme: "https", Host: "wiki.example.invalid"}
	take := func(proxy *url.URL) *http.Transport {
		rt, err := trustedTransport(false, false, target, nil, proxy)
		if err != nil {
			t.Fatal(err)
		}
		return rt
	}
	direct := take(nil)
	for n := range 3 * maxTransports {
		take(&url.URL{Scheme: "http", Host: fmt.Sprintf("proxy-%d.example.invalid", n)})
		if take(nil) != direct {
			t.Fatal("a transport in use was dropped")
		}
	}
	trustedTransports.Lock()
	defer trustedTransports.Unlock()
	if n := len(trustedTransports.byKey); n != maxTransports {
		t.Errorf("%d transports are kept, want %d", n, maxTransports)
	}
}
