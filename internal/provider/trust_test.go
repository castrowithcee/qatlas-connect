package provider

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

const trustCanary = "marker-header"

// countingServer is a TLS test server that counts the requests it answers and fails the test when one
// carries no canary.
func countingServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var seen atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		if r.Header.Get("Authorization") != trustCanary {
			t.Errorf("request without the canary")
		}
	}))
	t.Cleanup(server.Close)
	return server, &seen
}

func serverPEM(server *httptest.Server) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// boundTo returns a context bound to a connection of a service at origin that trusts pemText.
func boundTo(origin, pemText string) context.Context {
	return secret.ForConnection(context.Background(), &config.Resolved{Name: "wiki", Credential: "wiki",
		Provider: "bookstack", BaseURL: origin, CACertificates: pemText})
}

func send(ctx context.Context, trust Trust, target string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", trustCanary)
	resp, err := NoRedirectClient(5*time.Second, nil, trust).Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

// A sealed request trusts the CA certificates of its service for the service's endpoint, and only there:
// another endpoint with the same certificate is refused before a request reaches it, and a request
// outside the encrypted vault gets the service's certificates too.
func TestServiceCertificatesCountOnlyForTheServiceEndpoint(t *testing.T) {
	a, seenA := countingServer(t)
	b, seenB := countingServer(t)
	ctx := boundTo(a.URL, serverPEM(a))

	if err := send(ctx, Trust{Sealed: true}, a.URL); err != nil {
		t.Fatalf("sealed request to the service = %v, want it to trust the service certificate", err)
	}
	err := send(ctx, Trust{Sealed: true}, b.URL)
	if failure := Transport("read", "the server", err); err == nil || failure.Class != ClassTLS {
		t.Fatalf("sealed request to another endpoint = %v, want a TLS failure", err)
	}
	if err := send(ctx, Trust{}, a.URL); err != nil {
		t.Fatalf("open request to the service = %v, want the service certificate trusted", err)
	}
	if seenA.Load() != 2 || seenB.Load() != 0 {
		t.Errorf("requests seen = %d and %d, want 2 at the service and none elsewhere", seenA.Load(), seenB.Load())
	}
}

// A sealed request without certificates of its service trusts the operating system alone; with
// SSL_CERT_FILE set, the failure names the ways to trust a certificate.
func TestSealedRequestNamesTheWayOutOfACertificateFailure(t *testing.T) {
	server, seen := countingServer(t)
	t.Setenv("SSL_CERT_FILE", t.TempDir()+"/ca.pem")
	for _, ctx := range []context.Context{boundTo(server.URL, ""), context.Background()} {
		err := send(ctx, Trust{Sealed: true}, server.URL)
		failure := Transport("read", "the server", err)
		if err == nil || failure.Class != ClassTLS {
			t.Fatalf("sealed request = %v, want a TLS failure", err)
		}
		hinted := strings.Contains(failure.Message, "add the certificate to the service (ca_certificates) and "+
			"approve its connections, or install it in the operating system")
		if hinted != (runtime.GOOS == "linux") || strings.Contains(failure.Message, trustCanary) {
			t.Errorf("message = %q, want the way out on Linux only and no secret", failure.Message)
		}
	}
	if seen.Load() != 0 {
		t.Errorf("requests seen = %d, want none", seen.Load())
	}
}

// A sealed http request never goes through a proxy from the environment; an https one does where the vault has no
// proxy settings.
func TestSealedHTTPRequestBypassesTheEnvironmentProxy(t *testing.T) {
	onSystem(t, "linux")
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	var direct atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { direct.Add(1) }))
	defer server.Close()
	proxyURL, _ := url.Parse(proxy.URL)
	previous := envProxy
	envProxy = func(*http.Request) (*url.URL, error) { return proxyURL, nil }
	t.Cleanup(func() { envProxy = previous })

	if err := send(boundTo(server.URL, ""), Trust{Sealed: true}, server.URL); err != nil {
		t.Fatal(err)
	}
	if proxied.Load() != 0 || direct.Load() != 1 {
		t.Errorf("proxied %d, direct %d, want the request sent direct", proxied.Load(), direct.Load())
	}
	for _, tc := range []struct {
		sealed bool
		target string
		want   *url.URL
	}{
		{true, server.URL, nil},
		{true, "https://wiki.example.invalid/", proxyURL},
		{false, server.URL, proxyURL},
		{false, "https://wiki.example.invalid/", proxyURL},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		if got, err := proxyFor(req, tc.sealed); err != nil || got != tc.want {
			t.Errorf("proxy of %s, sealed %v = %v, %v; want %v", tc.target, tc.sealed, got, err, tc.want)
		}
	}
}

// One trust uses one transport per proxy, and neither two trusts nor two proxies share one.
func TestTrustedTransportsAreKeptPerTrust(t *testing.T) {
	a, _ := countingServer(t)
	b, _ := countingServer(t)
	roots, err := config.ParseCACertificates(serverPEM(a))
	if err != nil {
		t.Fatal(err)
	}
	ua, _ := url.Parse(a.URL)
	ub, _ := url.Parse(b.URL)
	one, two := &url.URL{Scheme: "http", Host: "one.example.invalid"}, &url.URL{Scheme: "http", Host: "two.example.invalid"}
	proxied := func(sealed bool, u, proxy *url.URL) *http.Transport {
		rt, err := trustedTransport(false, sealed, u, roots, proxy)
		if err != nil {
			t.Fatal(err)
		}
		return rt
	}
	get := func(sealed bool, u *url.URL) *http.Transport { return proxied(sealed, u, nil) }
	if get(true, ua) != get(true, ua) || proxied(true, ua, one) != proxied(true, ua, one) {
		t.Error("the same trust built a second transport")
	}
	if get(true, ua) == get(true, ub) || get(true, ua) == get(false, ua) {
		t.Error("two trusts share a transport")
	}
	if proxied(true, ua, one) == proxied(true, ua, two) || proxied(true, ua, one) == get(true, ua) {
		t.Error("two proxies share a transport")
	}
}

// A TLS connection outside HTTP trusts what an HTTP request trusts: the service's certificates for its own
// endpoint only, and nothing else of the environment once sealed.
func TestTLSConfigFollowsTheTrustOfAnHTTPRequest(t *testing.T) {
	a, _ := countingServer(t)
	b, _ := countingServer(t)
	ctx := boundTo(a.URL, serverPEM(a))
	handshake := func(trust Trust, server *httptest.Server) error {
		addr := strings.TrimPrefix(server.URL, "https://")
		conn, err := (&tls.Dialer{Config: TLSConfig(ctx, trust, "127.0.0.1", addr)}).DialContext(ctx, "tcp", addr)
		if err == nil {
			_ = conn.Close()
		}
		return err
	}
	if err := handshake(Trust{Sealed: true}, a); err != nil {
		t.Errorf("sealed connection to the service = %v, want its certificate trusted", err)
	}
	if err := handshake(Trust{Sealed: true}, b); err == nil {
		t.Error("sealed connection to another endpoint trusted the service certificate")
	}
	open := TLSConfig(context.Background(), Trust{}, "mail.example.invalid", "mail.example.invalid:993")
	if open.RootCAs != nil || open.ServerName != "mail.example.invalid" || open.MinVersion != tls.VersionTLS12 {
		t.Errorf("open configuration = %+v, want Go's verification as before", open)
	}
	if TLSConfig(context.Background(), Trust{Sealed: true}, "x", "x:993").RootCAs == nil {
		t.Error("a sealed configuration leaves the roots to the environment")
	}
}

// The trust of a resolved secret is sealed for a secret of the encrypted vault, and a client sending several
// secrets is as strict as the strictest.
func TestTrustOfFollowsTheResolvedSecret(t *testing.T) {
	sealed, open := TrustOf(secret.Value{Sealed: true}), TrustOf(secret.Value{})
	if !sealed.Sealed || open.Sealed || !open.join(sealed).Sealed || open.join(open).Sealed {
		t.Errorf("TrustOf/join = %+v, %+v", sealed, open)
	}
	if rt, ok := NoRedirectClient(time.Second, nil, sealed).Transport.(trustTransport); !ok || !rt.sealed {
		t.Errorf("client transport = %#v, want a sealed trustTransport", rt)
	}
}
