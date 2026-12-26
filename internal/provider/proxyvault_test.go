package provider

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"golang.org/x/net/http/httpproxy"
)

// onSystem runs the test as on goos, or as on the system it runs on for "".
func onSystem(t *testing.T, goos string) {
	t.Helper()
	if goos != "" {
		t.Cleanup(config.SetVaultProxyGOOSForTest(goos))
	}
}

func openVault(t *testing.T) *vault.Vault {
	t.Helper()
	vault.LowerWorkFactorForTests()
	v := vault.New(t.TempDir())
	if err := v.Encrypt(rand.Text()); err != nil {
		t.Fatal(err)
	}
	return v
}

func setProxy(t *testing.T, v *vault.Vault, proxy, exceptions string, environment bool) {
	t.Helper()
	settings := vault.DefaultSettings()
	settings.Proxy, settings.ProxyExceptions, settings.EnvironmentProxy = proxy, exceptions, environment
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
}

// boundService is a connection to origin whose requests count for v as they do for a provider, without a secret sent.
func boundService(v *vault.Vault, origin, certificates, credentialType string) context.Context {
	return secret.NewWith(nil, nil, nil, nil).WithVault(v, nil).ForConnection(context.Background(), &config.Resolved{
		Name: "wiki", Credential: "wiki", Provider: "bookstack", BaseURL: origin, CACertificates: certificates,
		SecretRoles: []string{"token"}, Secrets: config.Credential{Type: credentialType}})
}

// anyAddressServer is a service at 0.0.0.0, which leads to loopback but is not exempt from a proxy as that is.
func anyAddressServer(t *testing.T) (origin, certificates string) {
	t.Helper()
	cert := deviceCert(t, func(c *x509.Certificate) { c.IPAddresses = []net.IP{net.IPv4zero} }, nil)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	t.Cleanup(server.Close)
	return "https://" + anyAddress(server.Listener), certPEM(cert.Certificate[0])
}

func anyAddress(l net.Listener) string {
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return net.JoinHostPort("0.0.0.0", port)
}

// testProxy leads every tunnel where it asks to, and counts the connections it gets. login is the user name and
// password of the last one.
type testProxy struct {
	url         string
	connections atomic.Int32
	login       atomic.Value
}

func newTestProxy(t *testing.T) *testProxy {
	t.Helper()
	p := &testProxy{}
	p.login.Store("")
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.login.Store(r.Header.Get("Proxy-Authorization"))
		out, err := net.Dial("tcp", r.Host)
		if r.Method != http.MethodConnect || err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer out.Close()
		w.WriteHeader(http.StatusOK)
		in, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer in.Close()
		go func() {
			_, _ = io.Copy(out, buffered)
			_ = out.Close()
		}()
		_, _ = io.Copy(in, out)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			p.connections.Add(1)
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	p.url = server.URL
	return p
}

func setEnvProxy(t *testing.T, proxy string) {
	t.Helper()
	previous := envProxy
	t.Cleanup(func() { envProxy = previous })
	named := httpproxy.Config{HTTPSProxy: proxy, HTTPProxy: proxy}
	envProxy = func(req *http.Request) (*url.URL, error) { return named.ProxyFunc()(req.URL) }
}

// Where the vault has proxy settings, they alone decide which proxy a connection with a credential in it uses, and an
// environment, of this process or of the caller, gets no connection. Elsewhere the environment decides as before.
func TestVaultSettingsDecideTheProxy(t *testing.T) {
	v := openVault(t)
	foreign := openVault(t)
	setProxy(t, foreign, "", "", true)
	for _, goos := range []string{"darwin", "windows", "linux", ""} {
		for _, caller := range []bool{false, true} {
			for name, tc := range map[string]struct {
				prepare func(t *testing.T, own string)
				// own and environment are whether the proxy of that name gets the request where the settings apply.
				own, environment bool
			}{
				"default":     {func(t *testing.T, _ string) { setProxy(t, v, "", "", false) }, false, false},
				"own proxy":   {func(t *testing.T, own string) { setProxy(t, v, own, "", false) }, true, false},
				"exception":   {func(t *testing.T, own string) { setProxy(t, v, own, "0.0.0.0", false) }, false, false},
				"environment": {func(t *testing.T, _ string) { setProxy(t, v, "", "", true) }, false, true},
				"settings of another vault": {func(t *testing.T, _ string) {
					data, err := os.ReadFile(filepath.Join(foreign.Dir(), "settings.age"))
					if err == nil {
						err = os.WriteFile(filepath.Join(v.Dir(), "settings.age"), data, 0o600)
					}
					if err != nil {
						t.Fatal(err)
					}
				}, false, false},
			} {
				t.Run(strings.Join([]string{goos, map[bool]string{true: "caller", false: "process"}[caller], name}, "/"), func(t *testing.T) {
					onSystem(t, goos)
					origin, certificates := anyAddressServer(t)
					own, environment := newTestProxy(t), newTestProxy(t)
					tc.prepare(t, own.url)
					if !config.VaultProxyApplies() {
						tc.own, tc.environment = false, true
					}
					ctx := boundService(v, origin, certificates, config.CredentialTypeVault)
					if caller {
						ctx = WithProxy(ctx, httpproxy.Config{HTTPSProxy: environment.url})
					} else {
						setEnvProxy(t, environment.url)
					}
					if err := send(ctx, Trust{}, origin); err != nil {
						t.Fatalf("the request failed: %v", err)
					}
					if (own.connections.Load() > 0) != tc.own || (environment.connections.Load() > 0) != tc.environment {
						t.Errorf("connections: own proxy %d, environment %d, want own %t, environment %t",
							own.connections.Load(), environment.connections.Load(), tc.own, tc.environment)
					}
				})
			}
		}
	}
}

// A vault that is locked here, and a sealed request that names no vault, keep the protection. A connection without a
// credential in the vault keeps the proxy of the environment, and http with a secret of the vault goes direct.
func TestVaultProxyWithoutReadableSettings(t *testing.T) {
	onSystem(t, "darwin")
	setEnvProxy(t, "http://environment.example.invalid:1")
	v := openVault(t)
	setProxy(t, v, "http://own.example.invalid:1", "", false)
	const service = "https://wiki.example.invalid/"
	for name, tc := range map[string]struct {
		ctx    context.Context
		target string
		trust  Trust
		want   string
	}{
		"open vault":     {boundService(v, service, "", config.CredentialTypeVault), service, Trust{}, "own.example.invalid:1"},
		"locked vault":   {boundService(vault.New(filepath.Dir(v.Dir())), service, "", config.CredentialTypeVault), service, Trust{}, ""},
		"no vault named": {context.Background(), service, Trust{Sealed: true}, ""},
		"keyring":        {boundService(v, service, "", config.CredentialTypeKeyring), service, Trust{}, "environment.example.invalid:1"},
		"http":           {boundService(v, service, "", config.CredentialTypeVault), "http://wiki.example.invalid/", Trust{Sealed: true}, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil).WithContext(tc.ctx)
		sealed, _ := trustFor(tc.ctx, tc.trust, req.URL)
		got, err := proxyFor(req, sealed)
		if err != nil || (got == nil) != (tc.want == "") || got != nil && got.Host != tc.want {
			t.Errorf("%s: proxy = %v, %v, want %q", name, got, err, tc.want)
		}
	}
}

// A new password in the proxy address counts from the next request on, and none ever reaches the text of a failure,
// not even where the proxy repeats it.
func TestVaultProxyPassword(t *testing.T) {
	onSystem(t, "darwin")
	v := openVault(t)
	origin, certificates := anyAddressServer(t)
	proxy := newTestProxy(t)
	withLogin := func(address, password string) string {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		u.User = url.UserPassword("agent", password)
		return u.String()
	}
	seen := map[any]bool{}
	for range 2 {
		setProxy(t, v, withLogin(proxy.url, rand.Text()), "", false)
		if err := send(boundService(v, origin, certificates, config.CredentialTypeVault), Trust{}, origin); err != nil {
			t.Fatal(err)
		}
		seen[proxy.login.Load()] = true
	}
	if len(seen) != 2 || seen[""] {
		t.Errorf("the proxy got %d different logins, want one per password", len(seen))
	}

	password := rand.Text() + "/:%"
	repeating, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repeating.Close() })
	go func() {
		for {
			conn, err := repeating.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Read(make([]byte, 4096))
			_, _ = io.WriteString(conn, "HTTP/1.1 407 "+password+" "+url.QueryEscape(password)+"\r\n\r\n")
			_ = conn.Close()
		}
	}()
	setProxy(t, v, withLogin("http://"+repeating.Addr().String(), password), "", false)
	err = send(boundService(v, origin, certificates, config.CredentialTypeVault), Trust{}, origin)
	failure := Transport("read", "the server", err)
	if err == nil || failure.Class != ClassUnreachable {
		t.Fatalf("a proxy that refuses = %v, want an unreachable server", err)
	}
	for _, text := range []string{err.Error(), failure.Error()} {
		if strings.Contains(text, password) || strings.Contains(text, url.QueryEscape(password)) {
			t.Error("the failure shows the password of the proxy")
		}
	}
}
