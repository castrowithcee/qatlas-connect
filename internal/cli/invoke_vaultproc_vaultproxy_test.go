package cli

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// settingsHint is what a failure says about the way to the proxy settings of the vault.
const settingsHint = "'qconnect vault settings --proxy'"

// anyAddress leads to l on loopback, but is not exempt from a proxy as loopback is.
func anyAddress(l net.Listener) string {
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return net.JoinHostPort("0.0.0.0", port)
}

// closedAddress is an address like that of anyAddress nobody listens at.
func closedAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return anyAddress(l)
}

func anyAddressCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4zero}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// countedTunnel is tunnelTo that counts the connections it gets.
func countedTunnel(t *testing.T, server *httptest.Server) (string, *atomic.Int32) {
	t.Helper()
	inner, _ := tunnelTo(t, server)
	var connections atomic.Int32
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			out, err := net.Dial("tcp", strings.TrimPrefix(inner, "http://"))
			if err != nil {
				_ = in.Close()
				continue
			}
			pipe := func(to, from net.Conn) {
				_, _ = to.(*net.TCPConn).ReadFrom(from)
				_ = to.Close()
			}
			go pipe(out, in)
			go pipe(in, out)
		}
	}()
	return "http://" + l.Addr().String(), &connections
}

// vaultProxyFixture has a connection secure to server and a connection closed to an address nobody listens at.
func vaultProxyFixture(t *testing.T, server *httptest.Server) *echoFixture {
	t.Helper()
	certificates := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.TLS.Certificates[0].Certificate[0]}))
	return remoteFixture(t, fmt.Sprintf(`version: 4
services:
  secure: {provider: echo, base_url: "https://%s", ca_certificates: %q}
  closed: {provider: echo, base_url: "https://%s"}
credentials:
  kept: {type: vault}
connections:
  secure: {service: secure, credential: kept}
  closed: {service: closed, credential: kept}
defaults: {}
`, anyAddress(server.Listener), certificates, closedAddress(t)))
}

// The vault process sends a call through the proxy its own settings name and gives none to the one its caller names.
// A changed setting counts from the next call on, and one it cannot trust allows nothing.
func TestTheVaultProcessFollowsItsProxySettings(t *testing.T) {
	for _, goos := range []string{"darwin", ""} {
		t.Run("on "+goos, func(t *testing.T) {
			if goos != "" {
				t.Cleanup(config.SetVaultProxyGOOSForTest(goos))
			}
			if !config.VaultProxyApplies() {
				t.Skip("this system has no proxy settings of the vault")
			}
			server := answering(t, "one", func(s *httptest.Server) {
				s.TLS = &tls.Config{Certificates: []tls.Certificate{anyAddressCertificate(t)}}
				s.StartTLS()
			})
			f := vaultProxyFixture(t, server)
			own, byOwn := countedTunnel(t, server)
			other, byOther := countedTunnel(t, server)
			environment, byEnvironment := countedTunnel(t, server)
			settings := vault.DefaultSettings()
			change := func(proxy, exceptions string, allowed bool) func() {
				return func() {
					settings.Proxy, settings.ProxyExceptions, settings.EnvironmentProxy = proxy, exceptions, allowed
					if err := f.vault.SetSettings(settings); err != nil {
						t.Fatal(err)
					}
				}
			}
			spoil := func() {
				if err := os.WriteFile(filepath.Join(f.vault.Dir(), "settings.age"), []byte("synthetic-garbage"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, step := range []struct {
				name    string
				prepare func()
				// want are the connections every proxy has got after the call.
				own, other, environment int32
			}{
				{"default", func() {}, 0, 0, 0},
				{"own proxy", change(own, "", false), 1, 0, 0},
				{"another one", change(other, "", false), 1, 1, 0},
				{"exception", change(own, "0.0.0.0", false), 1, 1, 0},
				{"environment", change("", "", true), 1, 1, 1},
				{"untrusted settings", spoil, 1, 1, 1},
			} {
				step.prepare()
				if got := f.remote("secure", httpproxy.Config{HTTPSProxy: environment}); got != `{"note":"one over HTTP/2"}` {
					t.Fatalf("%s: %s", step.name, got)
				}
				if a, b, c := byOwn.Load(), byOther.Load(), byEnvironment.Load(); a != step.own || b != step.other || c != step.environment {
					t.Errorf("%s: connections of the proxies %d, %d, %d, want %d, %d, %d", step.name, a, b, c,
						step.own, step.other, step.environment)
				}
			}
		})
	}
}

// A call and a connection test without a connection name the proxy of the environment that did not count.
func TestTheVaultProcessNamesAnIgnoredProxy(t *testing.T) {
	const proxy = "http://127.0.0.1:1"
	server := answering(t, "one", func(s *httptest.Server) {
		s.TLS = &tls.Config{Certificates: []tls.Certificate{anyAddressCertificate(t)}}
		s.StartTLS()
	})
	for _, tc := range []struct {
		goos, proxy string
		want        bool
	}{{"darwin", proxy, true}, {"darwin", "", false}, {"linux", proxy, false}} {
		t.Run(tc.goos+" "+tc.proxy, func(t *testing.T) {
			t.Cleanup(config.SetVaultProxyGOOSForTest(tc.goos))
			f := vaultProxyFixture(t, server)
			got := f.remote("closed", httpproxy.Config{HTTPSProxy: tc.proxy})
			if !strings.Contains(got, "could not be reached") || strings.Contains(got, settingsHint) != tc.want ||
				strings.Contains(got, "127.0.0.1") {
				t.Errorf("the call = %s, want the settings named %t and no address", got, tc.want)
			}
		})
		t.Run(tc.goos+" "+tc.proxy+" test", func(t *testing.T) {
			t.Cleanup(config.SetVaultProxyGOOSForTest(tc.goos))
			for _, name := range []string{"https_proxy", "NO_PROXY", "no_proxy"} {
				t.Setenv(name, "")
			}
			t.Setenv("HTTPS_PROXY", tc.proxy)
			f := newWindowFixture(t, false)
			f.answer = func(ctx context.Context, _ string) (provider.Class, error) {
				return classOfRequest(ctx, "https://"+closedAddress(t))
			}
			class, _, err := f.tester()(context.Background(), "kept")
			if named := err != nil && strings.Contains(err.Error(), settingsHint); class != provider.ClassUnreachable || named != tc.want {
				t.Errorf("the connection test = %s, %v, want the settings named %t", class, err, tc.want)
			}
		})
	}
}

func classOfRequest(ctx context.Context, target string) (provider.Class, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	resp, err := provider.NoRedirectClient(10*time.Second, nil, provider.Trust{}).Do(req)
	if err != nil {
		return provider.Transport("test", "the server", err).Class, nil
	}
	_ = resp.Body.Close()
	return provider.ClassOK, nil
}
