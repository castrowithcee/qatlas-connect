package provider

import (
	"context"
	"net/http"
	"net/url"

	"golang.org/x/net/http/httpproxy"
)

type proxyKey struct{}

// callProxy is the proxy settings of one call.
type callProxy struct {
	settings httpproxy.Config
	forURL   func(*url.URL) (*url.URL, error)
}

// WithProxy returns ctx whose requests go through the proxy that settings name, evaluated as Go evaluates the
// variables of the environment, and never through one the environment of this process names. The vault process
// sets it for every call it runs, to the settings of the caller.
func WithProxy(ctx context.Context, settings httpproxy.Config) context.Context {
	return context.WithValue(ctx, proxyKey{}, callProxy{settings: settings, forURL: settings.ProxyFunc()})
}

func callProxyFrom(ctx context.Context) (callProxy, bool) {
	proxy, ok := ctx.Value(proxyKey{}).(callProxy)
	return proxy, ok
}

// envProxy is the proxy the environment names for a request.
var envProxy = http.ProxyFromEnvironment

// proxyFor returns the proxy a request goes through, nil for none. A sealed request uses one only for https,
// which the proxy cannot read without a certificate the request trusts; as http it goes direct.
func proxyFor(req *http.Request, sealed bool) (*url.URL, error) {
	if sealed && req.URL.Scheme != "https" {
		return nil, nil
	}
	if proxy, ok := callProxyFrom(req.Context()); ok {
		return proxy.forURL(req.URL)
	}
	return envProxy(req)
}
