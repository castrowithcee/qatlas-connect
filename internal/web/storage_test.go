package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var checkedStorage = regexp.MustCompile(`name="(?:cred)?storage" value="([a-z]+)" checked`)

// preselected returns the storage the page starts on.
func preselected(t *testing.T, body string) string {
	t.Helper()
	m := checkedStorage.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no storage preselected:\n%s", body)
	}
	return m[1]
}

func wantVaultCredential(t *testing.T, store *config.Store, name string) {
	t.Helper()
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	if got := cfg.Credentials[name].Type; got != config.CredentialTypeVault {
		t.Fatalf("credential %s type = %q, want vault", name, got)
	}
}

func TestNewCredentialsDefaultToTheVault(t *testing.T) {
	v := encryptedTestVault(t)
	s, store, _, _ := newCredentialTestServer(t, v)
	cookie, csrf := coupleAndApprove(t, s, v)

	page := s.request(t, http.MethodGet, "/credentials/new?provider=wiki", s.addr, cookie, nil).Body.String()
	rec := s.postForm(t, "/credentials/new", s.addr, cookie, "http://"+s.addr, csrf, url.Values{
		"provider": {"wiki"}, "name": {"reader"}, "cfgver": {extractHiddenValue(t, page, "cfgver")},
		"storage": {preselected(t, page)}, "secret_token-id": {"id-1"}, "secret_token-secret": {"secret-1"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST status = %d, body: %s", rec.Code, rec.Body.String())
	}
	wantVaultCredential(t, store, "reader")
}

func TestGuidedSetupDefaultsToTheVault(t *testing.T) {
	v := encryptedTestVault(t)
	s, store, _, _ := newConnectionTestServer(t, v)
	cookie, csrf := coupleAndApprove(t, s, v)

	build := s.request(t, http.MethodGet, "/connections/new?provider=book", s.addr, cookie, nil).Body.String()
	form := url.Values{
		"provider": {"book"}, "service": {newServiceChoice}, "svcname": {"cloud"},
		"svcbaseurl": {"https://books.example.test"}, "credential": {newCredentialChoice}, "credname": {"reader"},
		"credstorage": {preselected(t, build)}, "connname": {"conn"}, "targets": {"lib1"},
		"permmode": {"default"}, "access": {"effects"},
	}
	review := s.request(t, http.MethodGet, "/connections/new/review?"+form.Encode(), s.addr, cookie, nil).Body.String()
	form.Set("cfgver", extractHiddenValue(t, review, "cfgver"))
	form.Set("secret_token-id", "id-1")
	form.Set("secret_token-secret", "secret-1")
	rec := s.postForm(t, "/connections/new/review", s.addr, cookie, "http://"+s.addr, csrf, form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST status = %d, body: %s", rec.Code, rec.Body.String())
	}
	wantVaultCredential(t, store, "reader")
}

// wantOnlyUnderAdvanced checks that the choice of field stands in the closed Advanced section, in order.
func wantOnlyUnderAdvanced(t *testing.T, body, field string, places ...string) {
	t.Helper()
	start := strings.Index(body, "<details")
	end := strings.Index(body, "</details>")
	if start < 0 || end < start {
		t.Fatalf("no Advanced section:\n%s", body)
	}
	section := body[start:end]
	if !strings.Contains(section, "<summary>Advanced</summary>") || strings.Contains(section, " open") {
		t.Fatalf("Advanced is not a closed section:\n%s", section)
	}
	last := -1
	for _, place := range places {
		at := strings.Index(section, `name="`+field+`" value="`+place+`"`)
		if at <= last {
			t.Fatalf("%s is missing or out of order:\n%s", place, section)
		}
		last = at
	}
	if rest := body[:start] + body[end:]; strings.Contains(rest, `type="radio" name="`+field+`"`) {
		t.Fatalf("the storage choice also stands outside Advanced:\n%s", rest)
	}
}

func TestStorageChoiceStandsUnderAdvanced(t *testing.T) {
	s, _, _, _ := newConnectionTestServer(t, nil)
	cookie, _ := coupleAndApprove(t, s, nil)
	get := func(target string) string {
		return s.request(t, http.MethodGet, target, s.addr, cookie, nil).Body.String()
	}
	wantOnlyUnderAdvanced(t, get("/credentials/new?provider=book"), "storage", "vault", "keyring", "env")
	wantOnlyUnderAdvanced(t, get("/connections/new?provider=book"), "credstorage", "vault", "keyring", "env")
	wantOnlyUnderAdvanced(t, get("/credentials/new/payload"), "storage", "vault", "keyring")
}

// hangingStore is a system keyring that never answers whether it is ready.
type hangingStore struct {
	*secret.MemoryStore
	asked atomic.Int32
}

func (h *hangingStore) Ready(ctx context.Context) error {
	h.asked.Add(1)
	<-ctx.Done()
	return ctx.Err()
}

// hangingKeyringServer is a server whose default store is a keyring that never answers, holding one
// credential ("old") that already uses it.
func hangingKeyringServer(t *testing.T) (*Server, *config.Store, *hangingStore) {
	t.Helper()
	_, store, _, _ := newCredentialTestServer(t, nil)
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	cfg.Defaults.SecretStore = config.CredentialTypeKeyring
	old := config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring}
	if err := cfg.SetCredential("old", old); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatalf("store.Save: %v", err)
	}
	keyring := &hangingStore{MemoryStore: secret.NewMemoryStore()}
	red := &redact.Redactor{}
	resolver := secret.NewWith(func(string) string { return "" }, keyring, nil, red)
	s, err := New(fixedOverview(testOverview()), nil, manage.New(store, resolver, connlog.SurfaceWeb, red), resolver, red, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(s.close)
	return s, store, keyring
}

func TestUnreachableKeyringCannotBeChosen(t *testing.T) {
	s, store, keyring := hangingKeyringServer(t)
	cookie, csrf := coupleAndApprove(t, s, nil)

	// within runs one request and checks that it asked the keyring once and waited for no second limit.
	within := func(run func() string) string {
		before, start := keyring.asked.Load(), time.Now()
		body := run()
		if asked, took := keyring.asked.Load()-before, time.Since(start); asked != 1 || took >= 4*time.Second {
			t.Fatalf("asked %d times in %s, want once within the readiness limit", asked, took)
		}
		return body
	}

	page := within(func() string {
		return s.request(t, http.MethodGet, "/credentials/new?provider=wiki", s.addr, cookie, nil).Body.String()
	})
	for _, want := range []string{`value="keyring" disabled>`, "the system keyring (not available)",
		`<p class="notice" role="status">` + keyringSwappedNote} {
		if !strings.Contains(page, want) {
			t.Fatalf("page lacks %q:\n%s", want, page)
		}
	}
	if got := preselected(t, page); got != config.CredentialTypeVault {
		t.Fatalf("preselected = %q, want vault", got)
	}

	refused := within(func() string {
		return s.postForm(t, "/credentials/new", s.addr, cookie, "http://"+s.addr, csrf, url.Values{
			"provider": {"wiki"}, "name": {"new"}, "cfgver": {extractHiddenValue(t, page, "cfgver")},
			"storage": {"keyring"}, "secret_token-id": {"id-1"}, "secret_token-secret": {"secret-1"},
		}).Body.String()
	})
	if !strings.Contains(refused, advancedKeyringOff) {
		t.Fatalf("the keyring was not refused:\n%s", refused)
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	if _, made := cfg.Credentials["new"]; made {
		t.Fatal("a refused credential was saved")
	}

	detail := s.request(t, http.MethodGet, "/credentials/old", s.addr, cookie, nil).Body.String()
	if !strings.Contains(detail, "Secrets are kept in: the system keyring (not available)") {
		t.Fatalf("the existing credential does not keep its keyring:\n%s", detail)
	}
}
