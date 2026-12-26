package provider

import (
	"context"
	"net/http"
	"net/url"

	"golang.org/x/net/http/httpproxy"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

type proxyKey struct{}

// callProxy is the proxy settings of one call.
type callProxy struct {
	settings httpproxy.Config
	forURL   func(*url.URL) (*url.URL, error)
}

// WithProxy returns ctx whose requests go through the proxy that settings name, evaluated as Go evaluates the
// variables of the environment, and never through one the environment of this process names. The vault process
// sets it for every call it runs, to the settings of the caller. It counts no more than the environment does; see
// proxyFor.
func WithProxy(ctx context.Context, settings httpproxy.Config) context.Context {
	return context.WithValue(ctx, proxyKey{}, callProxy{settings: settings, forURL: settings.ProxyFunc()})
}

func callProxyFrom(ctx context.Context) (callProxy, bool) {
	proxy, ok := ctx.Value(proxyKey{}).(callProxy)
	return proxy, ok
}

// envProxy is the proxy the environment names for a request.
var envProxy = http.ProxyFromEnvironment

// environmentProxy is the proxy the environment of the caller names for a request.
func environmentProxy(req *http.Request) (*url.URL, error) {
	if proxy, ok := callProxyFrom(req.Context()); ok {
		return proxy.forURL(req.URL)
	}
	return envProxy(req)
}

// proxyFor returns the proxy a request goes through, nil for none. A sealed request uses one only for https,
// which the proxy cannot read without a certificate the request trusts; as http it goes direct. Where the vault has
// proxy settings, they decide for a sealed request, not the environment.
func proxyFor(req *http.Request, sealed bool) (*url.URL, error) {
	if sealed && req.URL.Scheme != "https" {
		return nil, nil
	}
	if own, decides := vaultProxy(req, sealed); decides {
		return own, nil
	}
	return environmentProxy(req)
}

// vaultProxy returns the proxy the settings of the vault name for a request, nil for none, and whether they decide
// instead of the environment.
func vaultProxy(req *http.Request, sealed bool) (own *url.URL, decides bool) {
	if !sealed || req.URL.Scheme != "https" || !config.VaultProxyApplies() {
		return nil, false
	}
	settings := secret.VaultSettings(req.Context())
	if settings.EnvironmentProxy {
		return nil, false
	}
	proxy := httpproxy.Config{HTTPSProxy: settings.Proxy, NoProxy: settings.ProxyExceptions}
	own, _ = proxy.ProxyFunc()(req.URL) // it fails only for http
	return own, true
}
