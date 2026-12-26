package provider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/httpx"
)

// Trust carries what a client needs to know about the secret it sends, so the one place that builds every
// provider client can decide whom the client trusts. Build it with TrustOf from the resolved secret the
// request carries; the zero value is a secret outside the encrypted vault.
//
// A request bound to its connection (see secret.ForConnection) also carries it: whether a secret of an
// encrypted vault was handed out for it, whether the connection's credential lies in one, and the CA
// certificates of its service. Any sealing counts.
type Trust struct {
	// Sealed marks a secret of an encrypted vault: the client trusts no certificate the environment names.
	Sealed bool
}

// TrustOf returns the Trust of a resolved secret.
func TrustOf(value secret.Value) Trust { return Trust{Sealed: value.Sealed} }

// join returns the Trust of a client that sends the secrets of both t and o: the stricter of the two.
func (t Trust) join(o Trust) Trust { return Trust{Sealed: t.Sealed || o.Sealed} }

// NoRedirectClient returns an HTTP client that bounds every request by timeout and never follows a
// redirect, so a credential in a request can only reach the origin the caller configured. rt is the round
// tripper to use; nil is the transport that applies trust (see trustTransport). Callers pass their
// test-replaceable transport at the time they build the client; only tests set one, which a guard test
// enforces. Every provider builds its client here or in RedirectClient, which a guard test enforces too.
func NoRedirectClient(timeout time.Duration, rt http.RoundTripper, trust Trust) *http.Client {
	return httpx.NoRedirectClient(timeout, roundTripper(rt, trust))
}

// RedirectClient is NoRedirectClient for a provider that decides about redirects itself: check is the
// client's CheckRedirect.
func RedirectClient(timeout time.Duration, rt http.RoundTripper, trust Trust,
	check func(req *http.Request, via []*http.Request) error) *http.Client {
	return &http.Client{Timeout: timeout, Transport: roundTripper(rt, trust), CheckRedirect: check}
}

func roundTripper(rt http.RoundTripper, trust Trust) http.RoundTripper {
	if rt != nil {
		return rt
	}
	return trustTransport{sealed: trust.Sealed}
}

// trustTransport decides per request whom it trusts. A request that may carry a secret of an encrypted
// vault trusts the operating system's certificates, never one SSL_CERT_FILE or SSL_CERT_DIR names, and as
// http it never goes through a proxy (see proxyFor). The CA certificates of a service count only for
// requests to an address of that service. Every other request goes through Go's default transport, but one of a
// call with proxy settings of its own (see WithProxy) never does.
type trustTransport struct{ sealed bool }

func (t trustTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = guardBody(req)
	sealed, roots := trustFor(req.Context(), Trust{Sealed: t.sealed}, req.URL)
	rt, err := transportFor(req, sealed, roots)
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	resp, err := membudget.RoundTrip(req, rt)
	return resp, markIgnored(sealed, err)
}

func transportFor(req *http.Request, sealed bool, roots []*x509.Certificate) (http.RoundTripper, error) {
	if _, ok := callProxyFrom(req.Context()); !ok && !sealed && len(roots) == 0 {
		return http.DefaultTransport, nil
	}
	proxy, err := proxyFor(req, sealed)
	if err != nil {
		return nil, err
	}
	return trustedTransport(membudget.From(req.Context()) != nil, sealed, req.URL, roots, proxy)
}

// trustFor returns whether a connection to u for the request ctx with a secret of trust is sealed, and the
// CA certificates of its service that count for u.
func trustFor(ctx context.Context, trust Trust, u *url.URL) (bool, []*x509.Certificate) {
	addresses, roots := secret.ServiceRoots(ctx)
	if !slices.ContainsFunc(addresses, func(address string) bool { return sameEndpoint(u, address) }) {
		roots = nil
	}
	// Plain http verifies no certificate, so a connection without a secret keeps the environment's proxy.
	sealed := trust.Sealed || secret.Sealed(ctx) || u.Scheme != "http" && secret.VaultConnection(ctx)
	return sealed, roots
}

// TLSConfig returns the configuration of a TLS connection outside HTTP to addr, host and port, verified for
// serverName, that may carry a secret of trust for the request ctx. It trusts what a client of this package
// trusts for a request to addr; nil RootCAs leaves the verification to Go as before. Where the operating
// system's certificates cannot be read, it trusts none.
func TLSConfig(ctx context.Context, trust Trust, serverName, addr string) *tls.Config {
	cfg := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
	sealed, roots := trustFor(ctx, trust, &url.URL{Host: addr})
	if !sealed && len(roots) == 0 {
		return cfg
	}
	pool, err := trustedPool(sealed, roots)
	if err != nil {
		pool = x509.NewCertPool()
	}
	cfg.RootCAs = pool
	return cfg
}

// The bounds of peerCertificates: what it reads from a server nobody trusts yet, and how long it waits for one
// address to take the connection.
const (
	maxHandshakeBytes = 256 << 10
	peerDialTimeout   = 4 * time.Second
)

// peerCertificates returns the certificates the server at addr shows for serverName, unverified. It connects
// to addr itself, never through a proxy, sends nothing but the handshake and, for a STARTTLS form, the fixed
// words before it (see startTLS), and closes the connection before it returns: the one unverified connection
// of this build never leaves this function, so nothing can be sent over it. ctx must have a deadline.
func peerCertificates(ctx context.Context, form config.AddressForm, serverName string,
	addr netip.AddrPort) ([]*x509.Certificate, error) {
	raw, err := (&net.Dialer{Timeout: peerDialTimeout}).DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return nil, err
	}
	defer raw.Close()
	defer context.AfterFunc(ctx, func() { _ = raw.Close() })()
	bounded := &boundedConn{Conn: raw, left: maxHandshakeBytes}
	if err := startTLS(bounded, form); err != nil {
		return nil, err
	}
	conn := tls.Client(bounded,
		&tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12, InsecureSkipVerify: true})
	if err := conn.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	return conn.ConnectionState().PeerCertificates, nil
}

// boundedConn fails once more than left bytes were read.
type boundedConn struct {
	net.Conn
	left int
}

func (c *boundedConn) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, errors.New("the server sent too much")
	}
	n, err := c.Conn.Read(p[:min(len(p), c.left)])
	c.left -= n
	return n, err
}

// TLSError marks err, a failure of a connection configured by TLSConfig for ctx and trust, so Transport
// names the way out of a certificate the connection did not trust from the environment.
func TLSError(ctx context.Context, trust Trust, err error) error {
	return markIgnored(trust.Sealed || secret.Sealed(ctx) || secret.VaultConnection(ctx), err)
}

// markIgnored wraps a certificate failure of a sealed connection while SSL_CERT_FILE or SSL_CERT_DIR is set.
func markIgnored(sealed bool, err error) error {
	if err != nil && sealed && envRootsSet() && certificateFailure(err) {
		return &envRootsIgnored{err: err}
	}
	return err
}

// maxTransports bounds the kept transports, since a vault process lives long and its callers name the proxies.
const maxTransports = 64

// maxStreamBuffer is what an HTTP/2 answer holds beyond the memory budget of its call while that call waits. Go's
// own default is 4 MiB.
const maxStreamBuffer = 512 << 10

type keptTransport struct {
	rt     *http.Transport
	sealed bool
	// used is the turn of the last request that took the transport.
	used uint64
}

// trustedTransports holds one transport per trust and proxy: sealed or not, the endpoint with the CA
// certificates it adds, and the proxy, apart for calls with a memory budget. A transport keeps its connections, so
// no two trusts share one, and neither do two proxies: a transport finds an open HTTP/2 connection by its address
// alone. The sealed ones are all replaced once system, the certificates of the operating system, changes.
var trustedTransports = struct {
	sync.Mutex
	turn   uint64
	system *x509.CertPool
	byKey  map[string]*keptTransport
}{byKey: map[string]*keptTransport{}}

func trustedTransport(bounded, sealed bool, u *url.URL, roots []*x509.Certificate, proxy *url.URL) (*http.Transport, error) {
	var key strings.Builder
	if bounded {
		key.WriteString("bounded ")
	}
	if sealed {
		key.WriteString("sealed")
	}
	key.WriteString("\x00")
	if proxy != nil {
		key.WriteString(proxy.String())
	}
	key.WriteString("\x00")
	if len(roots) > 0 {
		key.WriteString(endpointOf(u))
		for _, cert := range roots {
			key.WriteString(" " + string(cert.Raw))
		}
	}
	rt, dropped, err := keepTransport(key.String(), sealed, func() (*http.Transport, error) {
		rt, err := newTransport(sealed, roots, proxy)
		if err == nil && bounded {
			rt.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: maxStreamBuffer}
		}
		return rt, err
	})
	for _, old := range dropped {
		// Its running requests go on, and their connections close after them.
		old.CloseIdleConnections()
	}
	return rt, err
}

// keepTransport returns the transport kept under key, or builds and keeps one. dropped are those it no longer
// keeps, because their certificates are outdated or it had to make room.
func keepTransport(key string, sealed bool,
	build func() (*http.Transport, error)) (rt *http.Transport, dropped []*http.Transport, err error) {
	trustedTransports.Lock()
	defer trustedTransports.Unlock()
	if sealed {
		// Read under the lock, so no request brings certificates older than those of another before it.
		if dropped, err = retireOutdated(); err != nil {
			return nil, nil, err
		}
	}
	trustedTransports.turn++
	if kept, ok := trustedTransports.byKey[key]; ok {
		kept.used = trustedTransports.turn
		return kept.rt, dropped, nil
	}
	if rt, err = build(); err != nil {
		return nil, dropped, err
	}
	if len(trustedTransports.byKey) >= maxTransports {
		oldest, first := "", trustedTransports.turn
		for key, kept := range trustedTransports.byKey {
			if kept.used < first {
				oldest, first = key, kept.used
			}
		}
		dropped = append(dropped, trustedTransports.byKey[oldest].rt)
		delete(trustedTransports.byKey, oldest)
	}
	trustedTransports.byKey[key] = &keptTransport{rt: rt, sealed: sealed, used: trustedTransports.turn}
	return rt, dropped, nil
}

// retireOutdated removes every sealed transport once the certificates of the operating system changed, and
// returns them. The caller holds the lock of trustedTransports.
func retireOutdated() (dropped []*http.Transport, err error) {
	system, err := osRoots()
	if err != nil || system == nil {
		return nil, errNoSystemRoots
	}
	if trustedTransports.system != nil && !trustedTransports.system.Equal(system) {
		for key, kept := range trustedTransports.byKey {
			if kept.sealed {
				dropped = append(dropped, kept.rt)
				delete(trustedTransports.byKey, key)
			}
		}
	}
	trustedTransports.system = system
	return dropped, nil
}

// newTransport has the settings of Go's default transport; only the TLS configuration and the proxy differ.
func newTransport(sealed bool, roots []*x509.Certificate, proxy *url.URL) (*http.Transport, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if sealed || len(roots) > 0 {
		pool, err := trustedPool(sealed, roots)
		if err != nil {
			return nil, err
		}
		cfg.RootCAs = pool
	}
	return &http.Transport{
		Proxy:                 http.ProxyURL(proxy),
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		TLSClientConfig:       cfg,
	}, nil
}

// trustedPool returns the certificates a sealed or open connection trusts, with roots added.
func trustedPool(sealed bool, roots []*x509.Certificate) (*x509.CertPool, error) {
	pool, err := basePool(sealed)
	if err != nil {
		return nil, err
	}
	for _, cert := range roots {
		pool.AddCert(cert)
	}
	return pool, nil
}

// errNoSystemRoots reports that the operating system's certificates could not be read for a sealed request.
var errNoSystemRoots = errors.New("the certificates of the operating system could not be read")

// basePool returns a copy of the certificates every request of a trust starts from: sealed, those of the
// operating system alone; otherwise Go's system pool, which on Linux follows SSL_CERT_FILE and SSL_CERT_DIR.
func basePool(sealed bool) (*x509.CertPool, error) {
	if !sealed {
		return x509.SystemCertPool()
	}
	pool, err := osRoots()
	if err != nil || pool == nil {
		return nil, errNoSystemRoots
	}
	return pool.Clone(), nil
}

// sameEndpoint reports whether u addresses the host and port of address, whatever the schemes: a mail server is
// dialled by host and port alone.
func sameEndpoint(u *url.URL, address string) bool {
	o, err := url.Parse(address)
	return err == nil && o.Host != "" && endpointOf(o) == endpointOf(u)
}

func endpointOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		if u.Scheme == "http" {
			port = "80"
		} else if standard := config.AddressForm(u.Scheme).Port(); standard > 0 {
			port = strconv.Itoa(standard)
		}
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// certificateFailure reports whether err says that the server's certificate was not trusted.
func certificateFailure(err error) bool {
	var (
		certErr    *tls.CertificateVerificationError
		authErr    x509.UnknownAuthorityError
		invalidErr x509.CertificateInvalidError
	)
	return errors.As(err, &certErr) || errors.As(err, &authErr) || errors.As(err, &invalidErr)
}

// envRootsIgnored is a certificate failure of a sealed request while SSL_CERT_FILE or SSL_CERT_DIR is set,
// which the request did not consult.
type envRootsIgnored struct{ err error }

func (e *envRootsIgnored) Error() string { return e.err.Error() }
func (e *envRootsIgnored) Unwrap() error { return e.err }

// envRootsHint names the ways to trust a certificate for a secret of an encrypted vault.
const envRootsHint = "; a connection with a credential in the encrypted vault trusts no certificate " +
	"from SSL_CERT_FILE or SSL_CERT_DIR: for your own device, test the connection in 'qconnect tui' and " +
	"confirm the question, else add the certificate to the service (ca_certificates) and approve its " +
	"connections, or install it in the operating system"

// RedirectRefused reports a redirect a provider deliberately did not follow. Message is safe to publish:
// it names neither the location nor a credential. Return it from an http.Client CheckRedirect; Transport
// maps it to a provider error instead of an unreachable server, because a refused redirect is a policy
// decision.
type RedirectRefused struct{ Message string }

func (e *RedirectRefused) Error() string { return e.Message }

// RetryAfter reads how long a provider asks a client to wait from the Retry-After header in seconds. Zero
// means the header is absent, not a positive whole number of seconds, or otherwise unusable. The wait is
// not capped; callers that bound it do so themselves.
func RetryAfter(h http.Header) time.Duration { return httpx.RetryAfter(h) }
