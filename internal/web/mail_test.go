package web

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/mail"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A mailbox is set up in the browser with the real provider and local servers, and its test says which server
// does not work.
func TestMailboxSetupAndTest(t *testing.T) {
	for name, c := range map[string]struct {
		b    mailtest.Behaviour
		want string
	}{
		"works": {mailtest.Behaviour{}, "Test succeeded"},
		"receive down": {mailtest.Behaviour{DownReceive: true},
			"Test failed (unreachable): Server to receive failed: it cannot be reached"},
		"send login": {mailtest.Behaviour{SendPass: "other"},
			"Test failed (auth): Server to send failed: it does not accept the login"},
	} {
		t.Run(name, func(t *testing.T) { setUpMailbox(t, mailtest.New(t, c.b), c.want) })
	}
}

func mailWebServer(t *testing.T) (*Server, *config.Store) {
	t.Helper()
	reg := capability.NewRegistry()
	if err := mail.Register(reg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := config.NewStore(path, reg)
	red := &redact.Redactor{}
	resolver := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, red)
	tester := Tester(func(ctx context.Context, connection string) (provider.Class, error) {
		cfg, err := store.Load()
		if err != nil {
			return "", err
		}
		resolved, err := cfg.Resolve(connection, "")
		if err != nil {
			return "", err
		}
		return reg.TestConnection(ctx, resolved, resolver, red)
	})
	s, err := New(fixedOverview(testOverview()), nil, manage.New(store, resolver, connlog.SurfaceWeb, red), resolver, red, tester)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	return s, store
}

func setUpMailbox(t *testing.T, servers *mailtest.Servers, want string) {
	t.Helper()
	s, store := mailWebServer(t)
	cookie, csrf := coupleAndApprove(t, s, nil)
	post := func(path string, form url.Values) string {
		t.Helper()
		rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form)
		if rec.Code != http.StatusOK && rec.Code != http.StatusSeeOther {
			t.Fatalf("POST %s = %d: %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	form := url.Values{
		"provider": {"mail"}, "service": {newServiceChoice}, "svcname": {"post"},
		"credential": {newCredentialChoice}, "credname": {"account"}, "credstorage": {"keyring"},
		"connname": {"office"}, "targets": {"mailbox/box@example.test"}, "permmode": {"default"}, "access": {"effects"},
	}
	for purpose, address := range servers.Addresses(false) {
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		form.Set("addr_host_"+purpose, u.Hostname())
		form.Set("addr_port_"+purpose, u.Port())
		form.Set("addr_form_"+purpose, u.Scheme)
		form.Set("addr_shown_"+purpose, u.Scheme)
	}
	review := s.request(t, http.MethodGet, "/connections/new/review?"+form.Encode(), s.addr, cookie, nil).Body.String()
	form.Set("cfgver", extractHiddenValue(t, review, "cfgver"))
	form.Set("secret_username", "login-name")
	form.Set("secret_password", servers.Password)
	post("/connections/new/review", form)

	// The local servers have their own certificate, which a person trusts on the service.
	page := s.request(t, http.MethodGet, "/services/post/certificates", s.addr, cookie, nil).Body.String()
	post("/services/post/certificates", url.Values{"cfgver": {extractHiddenValue(t, page, "cfgver")}, "pem": {servers.PEM}})
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Services["post"].CACertificates == "" || cfg.Connections["office"].Service != "post" {
		t.Fatalf("not saved: %+v", cfg)
	}

	body := post("/connections/office/test", url.Values{})
	if !strings.Contains(body, want) || strings.Contains(body, servers.Password) || strings.Contains(body, "CANARY") {
		t.Errorf("test result lacks %q:\n%s", want, body)
	}
}
