package provider

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// trustStore stands temporary places in for those of the operating system's certificates.
func trustStore(t *testing.T) (bundle, dir string) {
	t.Helper()
	bundle, dir = filepath.Join(t.TempDir(), "bundle.pem"), t.TempDir()
	files, dirs := osCertFiles, osCertDirs
	t.Cleanup(func() { osCertFiles, osCertDirs = files, dirs })
	osCertFiles, osCertDirs = []string{bundle}, []string{dir}
	return bundle, dir
}

func writeCert(t *testing.T, path string, cert tls.Certificate) {
	t.Helper()
	if err := os.WriteFile(path, []byte(certPEM(cert.Certificate[0])), 0o600); err != nil {
		t.Fatal(err)
	}
}

// trustServer is a TLS server with a certificate of its own. Its path /slow tells started and waits for
// release; closed tells every connection it lost.
type trustServer struct {
	*httptest.Server
	started, release, closed chan struct{}
}

func newTrustServer(t *testing.T, cert tls.Certificate) *trustServer {
	t.Helper()
	s := &trustServer{started: make(chan struct{}), release: make(chan struct{}), closed: make(chan struct{}, 16)}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(s.started)
			<-s.release
		}
	}))
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			select {
			case s.closed <- struct{}{}:
			default:
			}
		}
	}
	s.StartTLS()
	t.Cleanup(s.Close)
	return s
}

func (s *trustServer) get(t *testing.T, path string) error {
	return send(t.Context(), Trust{Sealed: true}, s.URL+path)
}

// kept is the transport the next sealed request to s takes.
func (s *trustServer) kept(t *testing.T) *http.Transport {
	t.Helper()
	target, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := trustedTransport(false, true, target, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

// A running process follows the operating system's certificates: a certificate added there is trusted by the
// next request and a removed one no longer, on a new transport only then. The replaced transport closes its
// idle connections and lets its running requests finish.
func TestSealedRequestsFollowTheSystemCertificates(t *testing.T) {
	bundle, dir := trustStore(t)
	own := deviceCert(t, nil, nil)
	writeCert(t, bundle, deviceCert(t, nil, nil))
	server := newTrustServer(t, own)

	if server.get(t, "") == nil {
		t.Fatal("a certificate the system does not hold is trusted")
	}
	added := filepath.Join(dir, "own.pem")
	writeCert(t, added, own)
	if err := server.get(t, ""); err != nil {
		t.Fatalf("after adding the certificate: %v", err)
	}
	before := server.kept(t)
	if server.kept(t) != before {
		t.Error("an unchanged store built a new transport")
	}
	running := make(chan error, 1)
	go func() { running <- server.get(t, "/slow") }()
	<-server.started
	if err := server.get(t, ""); err != nil { // leaves a second, idle connection
		t.Fatal(err)
	}
	for len(server.closed) > 0 {
		<-server.closed
	}

	if err := os.Remove(added); err != nil {
		t.Fatal(err)
	}
	if server.get(t, "") == nil {
		t.Fatal("a removed certificate is still trusted")
	}
	if server.kept(t) == before {
		t.Error("the transport with the removed certificate is still kept")
	}
	for range 2 { // the refused connection and the idle one
		select {
		case <-server.closed:
		case <-time.After(10 * time.Second):
			t.Fatal("the replaced transport keeps its idle connection")
		}
	}
	close(server.release)
	if err := <-running; err != nil {
		t.Errorf("the running request: %v", err)
	}
}

// Certificates of the operating system that cannot be read trust nothing, not what was read before.
func TestUnreadableSystemCertificatesTrustNothing(t *testing.T) {
	bundle, _ := trustStore(t)
	own := deviceCert(t, nil, nil)
	writeCert(t, bundle, own)
	server := newTrustServer(t, own)
	if err := server.get(t, ""); err != nil {
		t.Fatal(err)
	}
	// A directory in place of the bundle cannot be read.
	if err := os.Remove(bundle); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	if pool, err := osRoots(); err == nil || pool != nil {
		t.Errorf("osRoots() of an unreadable store = %v, %v", pool, err)
	}
	if server.get(t, "") == nil {
		t.Error("a request is trusted while the store cannot be read")
	}
}
