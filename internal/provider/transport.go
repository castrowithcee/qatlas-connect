package provider

import (
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/httpx"
)

// Trust carries what a client needs to know about the secret it sends, so the one place that builds every
// provider client can decide whom the client trusts. Build it with TrustOf from the resolved secret the
// request carries; the zero value is a secret of unknown origin.
type Trust struct {
	// Source is the stage that delivered the secret.
	Source secret.Source
}

// TrustOf returns the Trust of a resolved secret.
func TrustOf(value secret.Value) Trust { return Trust{Source: value.Source} }

// NoRedirectClient returns an HTTP client that bounds every request by timeout and never follows a
// redirect, so a credential in a request can only reach the origin the caller configured. rt is the round
// tripper to use; nil is Go's default transport. Callers pass their test-replaceable transport at the time
// they build the client. Every provider builds its client here or in RedirectClient, which a guard test
// enforces.
func NoRedirectClient(timeout time.Duration, rt http.RoundTripper, _ Trust) *http.Client {
	return httpx.NoRedirectClient(timeout, rt)
}

// RedirectClient is NoRedirectClient for a provider that decides about redirects itself: check is the
// client's CheckRedirect.
func RedirectClient(timeout time.Duration, rt http.RoundTripper, _ Trust,
	check func(req *http.Request, via []*http.Request) error) *http.Client {
	return &http.Client{Timeout: timeout, Transport: rt, CheckRedirect: check}
}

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
