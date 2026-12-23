package n8n

import (
	"context"
	"net/http"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// Encoded characters of the installation path stay encoded in every request, and so do those of the request's
// own path.
func TestRequestsKeepTheEncodedInstallationPath(t *testing.T) {
	for base, want := range map[string]string{
		"":             "/api/v1/tags/a%2Fb",
		"/n8n/":        "/n8n/api/v1/tags/a%2Fb",
		"/a%3Fb":       "/a%3Fb/api/v1/tags/a%2Fb",
		"/a%23b/c%25d": "/a%23b/c%25d/api/v1/tags/a%2Fb",
		"/a b":         "/a%20b/api/v1/tags/a%2Fb",
	} {
		var calls []call
		var sent string
		serve(t, &calls, func(r *http.Request) (*http.Response, error) {
			sent = r.URL.EscapedPath()
			return jsonResponse(200, `{}`), nil
		})
		resolved := resolvedConnection()
		resolved.BaseURL = baseURL + base
		red := &redact.Redactor{}
		c, err := open(context.Background(), resolved, resolver(red, nil), red, freeLimiter())
		if err != nil {
			t.Fatalf("%q: %v", base, err)
		}
		var out struct{}
		if err := c.get(context.Background(), "get tag", "/tags/a%2Fb", nil, &out, maxResponseBytes); err != nil {
			t.Fatalf("%q: %v", base, err)
		}
		if sent != want {
			t.Errorf("%q: requested %q, want %q", base, sent, want)
		}
	}
}
