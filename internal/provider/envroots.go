package provider

import (
	"context"
	"errors"
	"sync/atomic"
)

type callerEnvRootsKey struct{}

// WithCallerEnvRoots tells the calls of ctx, which run for another process, whether SSL_CERT_FILE or
// SSL_CERT_DIR is set there. It only words a certificate failure and never changes what a call trusts.
func WithCallerEnvRoots(ctx context.Context, set bool) context.Context {
	return context.WithValue(ctx, callerEnvRootsKey{}, set)
}

type ignoredRootsKey struct{}

// NameIgnoredRoots runs a connection test and, where it failed on a certificate while SSL_CERT_FILE or
// SSL_CERT_DIR is set, says in its explanation that they do not count. A tester returns a class only, which
// cannot say so.
func NameIgnoredRoots(ctx context.Context, test func(context.Context) (Class, error)) (Class, error) {
	ignored := &atomic.Bool{}
	class, err := test(context.WithValue(ctx, ignoredRootsKey{}, ignored))
	if class != ClassTLS || !ignored.Load() {
		return class, err
	}
	var failed *TestFailure
	switch {
	case err == nil:
		return class, &TestFailure{Class: class, Text: "the secure connection failed" + envRootsHint}
	case errors.As(err, &failed):
		return class, &TestFailure{Class: class, Text: failed.Text + envRootsHint}
	}
	return class, err
}

// markIgnored wraps a certificate failure of a sealed connection while SSL_CERT_FILE or SSL_CERT_DIR is set,
// here or where the call came from.
func markIgnored(ctx context.Context, sealed bool, err error) error {
	caller, _ := ctx.Value(callerEnvRootsKey{}).(bool)
	if err == nil || !sealed || !(caller || EnvRootsSet()) || !certificateFailure(err) {
		return err
	}
	if ignored, ok := ctx.Value(ignoredRootsKey{}).(*atomic.Bool); ok {
		ignored.Store(true)
	}
	return &envRootsIgnored{err: err}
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
