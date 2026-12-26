package cli

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
	"golang.org/x/net/http/httpproxy"
)

const echoRemote = "echo.remote.get"

// readRemote sends the secret of the connection to its service and answers what came back.
func readRemote(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	_ json.RawMessage) (any, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolved.BaseURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", value.Secret)
	resp, err := provider.NoRedirectClient(10*time.Second, nil, provider.TrustOf(value)).Do(req)
	if err != nil {
		return nil, provider.Transport("echo", "the server", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return map[string]any{"note": string(body)}, err
}

// answering is a server that answers name and the protocol of a request that carries the secret of the vault.
func answering(t *testing.T, name string, start func(*httptest.Server)) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != canaryVault {
			t.Errorf("%s got a request without the secret", name)
		}
		_, _ = fmt.Fprintf(w, "%s over HTTP/%d", name, r.ProtoMajor)
	}))
	server.EnableHTTP2 = true
	start(server)
	t.Cleanup(server.Close)
	return server
}

// tunnelTo is a proxy that leads every tunnel to server, and counts the requests it could read.
func tunnelTo(t *testing.T, server *httptest.Server) (string, *atomic.Int32) {
	t.Helper()
	readable := &atomic.Int32{}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			readable.Add(1)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		out, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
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
	t.Cleanup(proxy.Close)
	return proxy.URL, readable
}

// proxyFixture has a connection secure whose service only a proxy leads to, and a connection plain to a server
// over http at an address that is not exempt from a proxy.
func proxyFixture(t *testing.T, certificates string, plain *httptest.Server) *echoFixture {
	t.Helper()
	_, port, err := net.SplitHostPort(plain.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(certificates)
	return remoteFixture(t, fmt.Sprintf(`version: 4
services:
  secure: {provider: echo, base_url: https://example.com, ca_certificates: %s}
  plain: {provider: echo, base_url: "http://0.0.0.0:%s"}
credentials:
  kept: {type: vault}
connections:
  secure: {service: secure, credential: kept}
  plain: {service: plain, credential: kept}
defaults: {}
`, quoted, port))
}

// remoteFixture is newEchoFixtureOf with the tool echoRemote.
func remoteFixture(t *testing.T, content string) *echoFixture {
	t.Helper()
	f := newEchoFixtureOf(t, content)
	descriptor := capability.Descriptor{ID: echoRemote, Version: 1, Description: "Echo", Provider: "echo",
		Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
			Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
		InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}
	if err := f.registry.Register("echo", capability.Operation{Descriptor: descriptor, Handler: readRemote}); err != nil {
		t.Fatal(err)
	}
	return f
}

// remote calls the tool as a caller with these proxy settings and returns the result, or the error.
func (f *echoFixture) remote(connection string, settings httpproxy.Config) string {
	data, err := f.sendCall(map[string]any{"config_path": f.path, "proxy": settings, "request": application.InvokeRequest{
		Operation: echoRemote, Connection: connection, Arguments: json.RawMessage(`{}`)}})
	if err != nil {
		return err.Error()
	}
	outcome := application.DecodeOutcome(data)
	if outcome.Err != nil {
		return outcome.Err.Error()
	}
	return string(outcome.Response.Result)
}

// Each caller reaches its service through its own proxy, also at the same time and while a connection through the
// other proxy to the same address is open. No proxy gets to read a request with a secret of the vault. This holds
// where the vault has no proxy settings.
func TestCallersKeepTheirOwnProxies(t *testing.T) {
	t.Cleanup(config.SetVaultProxyGOOSForTest("linux"))
	one := answering(t, "one", (*httptest.Server).StartTLS)
	two := answering(t, "two", (*httptest.Server).StartTLS)
	plain := answering(t, "plain", (*httptest.Server).Start)
	first, readableByFirst := tunnelTo(t, one)
	second, readableBySecond := tunnelTo(t, two)
	f := proxyFixture(t, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: one.Certificate().Raw})), plain)

	var wg sync.WaitGroup
	for proxy, want := range map[string]string{first: `{"note":"one over HTTP/2"}`, second: `{"note":"two over HTTP/2"}`} {
		for range 4 {
			wg.Go(func() {
				for range 3 {
					if got := f.remote("secure", httpproxy.Config{HTTPSProxy: proxy}); got != want {
						t.Errorf("through %s: %s, want %s", proxy, got, want)
					}
				}
			})
		}
	}
	wg.Wait()

	if got := f.remote("plain", httpproxy.Config{HTTPProxy: first, HTTPSProxy: first}); got != `{"note":"plain over HTTP/1"}` {
		t.Errorf("over http: %s, want the request sent direct", got)
	}
	// The standard library reads these variables once; it must not keep those of this test for later ones.
	_, _ = http.ProxyFromEnvironment(httptest.NewRequest(http.MethodGet, "http://example.invalid", nil))
	for name, proxy := range map[string]string{"one": first, "two": second} {
		t.Setenv("https_proxy", "")
		t.Setenv("HTTPS_PROXY", proxy)
		code, stdout, stderr := runRegistry(t, f.registry, "invoke", echoRemote, "--connection", "secure", "--config", f.path)
		if code != exitOK || !strings.Contains(stdout, name+" over HTTP/2") {
			t.Errorf("with HTTPS_PROXY set to the proxy of %s: exit %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if n := readableByFirst.Load() + readableBySecond.Load(); n != 0 {
		t.Errorf("the proxies could read %d requests, want none", n)
	}
}
