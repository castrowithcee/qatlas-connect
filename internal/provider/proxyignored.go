package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync/atomic"
)

type ignoredProxyKey struct{}

// WatchIgnoredProxy returns a context whose requests report to ignored whether the last of them got no connection
// while the environment names a proxy for it that did not count.
func WatchIgnoredProxy(ctx context.Context) (watched context.Context, ignored func() bool) {
	mark := new(atomic.Bool)
	return context.WithValue(ctx, ignoredProxyKey{}, mark), mark.Load
}

func ignoredProxyMark(ctx context.Context) *atomic.Bool {
	if mark, ok := ctx.Value(ignoredProxyKey{}).(*atomic.Bool); ok {
		return mark
	}
	return new(atomic.Bool)
}

// ignoredProxyHint names no address: the one of a proxy may hold a password.
const ignoredProxyHint = "; the proxy of the environment was not used, because a connection with a credential in " +
	"the encrypted vault uses only the proxy of the vault settings, which only a person sets: in 'qconnect tui' " +
	"(Settings, Vault) or with 'qconnect vault settings --proxy'"

// NameIgnoredProxy adds to err, the failure of requests that WatchIgnoredProxy reported, why the proxy did not count,
// unless something else than the missing connection is the reason.
func NameIgnoredProxy(err error) error {
	var failed *Error
	if !errors.As(err, &failed) || !noConnection(failed.Class) {
		return err
	}
	return fmt.Errorf("%w%s", err, ignoredProxyHint)
}

// NameIgnoredProxyOfTest is NameIgnoredProxy for a connection test that ended with class and err. subject is that of
// Explain, whose text a tester leaves to the surfaces.
func NameIgnoredProxyOfTest(class Class, subject string, err error) error {
	var failed *TestFailure
	switch {
	case !noConnection(class):
		return err
	case err == nil:
		return &TestFailure{Class: class, Text: Explain(class, subject) + ignoredProxyHint}
	case errors.As(err, &failed):
		return &TestFailure{Class: class, Text: failed.Text + ignoredProxyHint}
	}
	return NameIgnoredProxy(err)
}

func noConnection(class Class) bool { return class == ClassUnreachable || class == ClassTimeout }

// watchProxy prepares a request for what its proxy means for a failure: the request to send, and what its error is
// after that. It sets the mark of WatchIgnoredProxy.
func watchProxy(req *http.Request, sealed bool) (*http.Request, func(error) error) {
	mark := ignoredProxyMark(req.Context())
	mark.Store(false)
	own, decides := vaultProxy(req, sealed)
	if !decides {
		return req, func(err error) error { return err }
	}
	named, err := environmentProxy(req)
	if err != nil || named == nil || own != nil && own.String() == named.String() {
		return req, func(err error) error { return withoutProxyPassword(own, err) }
	}
	connected := new(atomic.Bool)
	// A connection kept open may turn out closed, and net/http then asks for another one.
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GetConn: func(string) { connected.Store(false) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}))
	return req, func(err error) error {
		mark.Store(err != nil && !connected.Load() && !errors.Is(err, context.Canceled))
		return withoutProxyPassword(own, err)
	}
}

// ownProxyFailure is a failure behind a proxy whose address holds a password. Its text stands for the one of err,
// which a proxy may have written.
type ownProxyFailure struct{ err error }

func (e *ownProxyFailure) Error() string {
	return "the request through the proxy of the vault settings failed"
}
func (e *ownProxyFailure) Unwrap() error { return e.err }

func withoutProxyPassword(own *url.URL, err error) error {
	if err == nil || own == nil {
		return err
	}
	if _, ok := own.User.Password(); !ok {
		return err
	}
	return &ownProxyFailure{err}
}
