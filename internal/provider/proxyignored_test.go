package provider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"golang.org/x/net/http/httpproxy"
)

// closedAddress is a service nobody listens at, and that is not exempt from a proxy.
func closedAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return "https://" + anyAddress(l)
}

// ignoredBy sends a request with these proxies of the caller and returns its failure, named as a call names it.
func ignoredBy(ctx context.Context, target string, timeout time.Duration, caller httpproxy.Config) error {
	ctx, ignored := WatchIgnoredProxy(WithProxy(ctx, caller))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := NoRedirectClient(timeout, nil, Trust{}).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		return nil
	}
	err = error(Transport("read", "the server", err))
	if ignored() {
		err = NameIgnoredProxy(err)
	}
	return err
}

func TestAMissingConnectionNamesTheIgnoredProxy(t *testing.T) {
	v := openVault(t)
	closed := closedAddress(t)
	origin, _ := anyAddressServer(t)
	silent, err := net.Listen("tcp", "127.0.0.1:0") // takes connections and never answers
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = silent.Close() })
	const proxy = "http://proxy.example.invalid:3128"
	named := httpproxy.Config{HTTPSProxy: proxy}
	for name, tc := range map[string]struct {
		goos, target, credential string
		environment              bool
		caller                   httpproxy.Config
		class                    Class
		want                     bool
	}{
		"refused":            {"darwin", closed, config.CredentialTypeVault, false, named, ClassUnreachable, true},
		"on Windows":         {"windows", closed, config.CredentialTypeVault, false, named, ClassUnreachable, true},
		"no answer":          {"darwin", "https://" + anyAddress(silent), config.CredentialTypeVault, false, named, ClassTimeout, true},
		"no proxy named":     {"darwin", closed, config.CredentialTypeVault, false, httpproxy.Config{HTTPProxy: proxy}, ClassUnreachable, false},
		"in NO_PROXY":        {"darwin", closed, config.CredentialTypeVault, false, httpproxy.Config{HTTPSProxy: proxy, NoProxy: "0.0.0.0"}, ClassUnreachable, false},
		"another reason":     {"darwin", origin, config.CredentialTypeVault, false, named, ClassTLS, false},
		"proxy allowed":      {"darwin", closed, config.CredentialTypeVault, true, httpproxy.Config{HTTPSProxy: closed}, ClassUnreachable, false},
		"another credential": {"darwin", closed, config.CredentialTypeKeyring, false, httpproxy.Config{HTTPSProxy: closed}, ClassUnreachable, false},
		"on Linux":           {"linux", closed, config.CredentialTypeVault, false, httpproxy.Config{HTTPSProxy: closed}, ClassUnreachable, false},
	} {
		t.Run(name, func(t *testing.T) {
			onSystem(t, tc.goos)
			setProxy(t, v, "", "", tc.environment)
			timeout := 10 * time.Second
			if tc.class == ClassTimeout {
				timeout = 200 * time.Millisecond
			}
			err := ignoredBy(boundService(v, tc.target, "", tc.credential), tc.target, timeout, tc.caller)
			var failed *Error
			if !errors.As(err, &failed) || failed.Class != tc.class {
				t.Fatalf("the request = %v, want class %s", err, tc.class)
			}
			if got := strings.Contains(err.Error(), "'qconnect vault settings --proxy'"); got != tc.want ||
				strings.Contains(err.Error(), "proxy.example") {
				t.Errorf("message %q names the settings %t, want %t and no address", err, got, tc.want)
			}
		})
	}
}

// The last request decides, so a failure that has another reason names no proxy.
func TestAnIgnoredProxyIsForgottenWithTheNextRequest(t *testing.T) {
	onSystem(t, "darwin")
	v := openVault(t)
	origin, certificates := anyAddressServer(t)
	setEnvProxy(t, "http://proxy.example.invalid:3128")
	ctx, ignored := WatchIgnoredProxy(boundService(v, origin, certificates, config.CredentialTypeVault))
	if err := send(ctx, Trust{}, closedAddress(t)); err == nil || !ignored() {
		t.Fatalf("a request without a connection = %v, reported %t", err, ignored())
	}
	if err := send(ctx, Trust{}, origin); err != nil || ignored() {
		t.Errorf("a request with one = %v, reported %t", err, ignored())
	}
}

func TestNameIgnoredProxyOfTest(t *testing.T) {
	other := errors.New("could not run")
	for name, tc := range map[string]struct {
		class Class
		err   error
		text  string // before the hint, "" for the error as it is
	}{
		"class alone":      {ClassUnreachable, nil, Explain(ClassUnreachable, "Wiki")},
		"timeout":          {ClassTimeout, nil, Explain(ClassTimeout, "Wiki")},
		"text of its own":  {ClassUnreachable, &TestFailure{Class: ClassUnreachable, Text: "no mail server"}, "no mail server"},
		"another class":    {ClassAuth, nil, ""},
		"it could not run": {ClassUnreachable, other, ""},
	} {
		err := NameIgnoredProxyOfTest(tc.class, "Wiki", tc.err)
		var failed *TestFailure
		switch {
		case tc.text == "":
			if err != tc.err {
				t.Errorf("%s: %v, want it unchanged", name, err)
			}
		case !errors.As(err, &failed) || failed.Class != tc.class || failed.Text != tc.text+ignoredProxyHint:
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := NameIgnoredProxy(io.EOF); err != io.EOF {
		t.Errorf("an error of no provider = %v", err)
	}
}
