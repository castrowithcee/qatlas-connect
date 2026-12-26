package web

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

var shownRecoveryKey = regexp.MustCompile(`<code id="recovery-key"[^>]*>([^<]+)</code>`)

// recoveryKeyOf reads the key off its page.
func recoveryKeyOf(t *testing.T, page string) string {
	t.Helper()
	found := shownRecoveryKey.FindStringSubmatch(page)
	if found == nil {
		t.Fatal("the page shows no recovery key")
	}
	return html.UnescapeString(found[1])
}

// keepRecoveryKey follows rec to the page of the recovery key, confirms it, and returns the key and where the
// browser goes from there.
func keepRecoveryKey(t *testing.T, s *Server, cookie *http.Cookie, csrf string, redirect http.Header) (key, next string) {
	t.Helper()
	if got := redirect.Get("Location"); got != s.path(recoveryKeyPath) {
		t.Fatalf("the save leads to %q, want the recovery key", got)
	}
	page := s.request(t, http.MethodGet, recoveryKeyPath, s.addr, cookie, nil)
	key = recoveryKeyOf(t, page.Body.String())
	kept := s.postForm(t, recoveryKeyPath, s.addr, cookie, "http://"+s.addr, csrf, url.Values{"kept": {"1"}})
	if kept.Code != http.StatusSeeOther {
		t.Fatalf("the confirmation = %d, want the way on", kept.Code)
	}
	return key, savedLocation(kept)
}

// wantReset checks that key sets a new passphrase for v.
func wantReset(t *testing.T, v *vault.Vault, key string) {
	t.Helper()
	const fresh = "synthetic-fresh-passphrase"
	if err := v.ResetPassphrase(key, fresh); err != nil {
		t.Fatalf("ResetPassphrase: %v", err)
	}
	if err := v.VerifyPassphrase(fresh); err != nil {
		t.Fatalf("VerifyPassphrase: %v", err)
	}
}

// The first start shows the key once: every page leads to it until the person confirms it, nothing the browser
// may store or show elsewhere carries it, and afterwards it is gone, back button and repeated forms included.
func TestFirstVaultShowsTheRecoveryKeyOnce(t *testing.T) {
	v := vaultAbsent(t)
	s, _, _, _ := newCredentialTestServer(t, v)
	cookie, csrf := coupleAndApprove(t, s, nil)
	origin := "http://" + s.addr
	form := firstVaultForm(syntheticPassphrase, syntheticPassphrase)
	created := s.postForm(t, firstVaultPath, s.addr, cookie, origin, csrf, form)
	if created.Code != http.StatusSeeOther || created.Header().Get("Location") != s.path(recoveryKeyPath) {
		t.Fatalf("create = %d %q, want the recovery key", created.Code, created.Header().Get("Location"))
	}

	page := s.request(t, http.MethodGet, recoveryKeyPath, s.addr, cookie, nil)
	key := recoveryKeyOf(t, page.Body.String())
	if page.Header().Get("Cache-Control") != "no-store" {
		t.Error("the browser may store the key")
	}
	if strings.Contains(fmt.Sprint(created.Header(), page.Header()), key) {
		t.Error("a header carries the key")
	}
	if strings.Contains(page.Body.String(), `value="`+key) {
		t.Error("the key stands in a form field")
	}

	for _, target := range []string{"/", "/credentials/new", "/connections/new", "/services/book/certificates", firstVaultPath} {
		if got := s.request(t, http.MethodGet, target, s.addr, cookie, nil).Header().Get("Location"); got != s.path(recoveryKeyPath) {
			t.Errorf("%s leads to %q before the confirmation, want the recovery key", target, got)
		}
	}
	if again := s.postForm(t, firstVaultPath, s.addr, cookie, origin, csrf, form); again.Header().Get("Location") != s.path(recoveryKeyPath) {
		t.Errorf("the repeated form = %d, want the recovery key", again.Code)
	}
	unticked := s.postForm(t, recoveryKeyPath, s.addr, cookie, origin, csrf, url.Values{})
	if recoveryKeyOf(t, unticked.Body.String()) != key || !strings.Contains(unticked.Body.String(), "tick the box") {
		t.Error("the confirmation goes on without the tick, or shows another key")
	}

	if _, next := keepRecoveryKey(t, s, cookie, csrf, created.Header()); next != s.path("/connections/new") {
		t.Fatalf("the confirmation leads to %q, want the guided setup", next)
	}
	for name, rec := range map[string]int{
		"back":   s.request(t, http.MethodGet, recoveryKeyPath, s.addr, cookie, nil).Code,
		"resend": s.postForm(t, recoveryKeyPath, s.addr, cookie, origin, csrf, url.Values{"kept": {"1"}}).Code,
	} {
		if rec != http.StatusSeeOther {
			t.Errorf("%s = %d after the confirmation, want the overview", name, rec)
		}
	}
	if s.recoveryKey != nil {
		t.Error("the run still holds the key")
	}
	wantReset(t, v, key)
}

func TestTheRecoveryKeyPageIsGuarded(t *testing.T) {
	s, _, _, _ := newCredentialTestServer(t, vaultAbsent(t))
	cookie, csrf := coupleAndApprove(t, s, nil)
	origin := "http://" + s.addr
	s.postForm(t, firstVaultPath, s.addr, cookie, origin, csrf, firstVaultForm(syntheticPassphrase, syntheticPassphrase))
	stranger := &http.Cookie{Name: sessionCookieName, Value: "another-session"}
	form := url.Values{"kept": {"1"}}
	for name, got := range map[string]int{
		"uncoupled page":    s.request(t, http.MethodGet, recoveryKeyPath, s.addr, nil, nil).Code,
		"other session":     s.request(t, http.MethodGet, recoveryKeyPath, s.addr, stranger, nil).Code,
		"other host":        s.request(t, http.MethodGet, recoveryKeyPath, "example.test", cookie, nil).Code,
		"uncoupled confirm": s.postForm(t, recoveryKeyPath, s.addr, nil, origin, csrf, form).Code,
		"no token":          s.postForm(t, recoveryKeyPath, s.addr, cookie, origin, "", form).Code,
		"other origin":      s.postForm(t, recoveryKeyPath, s.addr, cookie, "http://example.test", csrf, form).Code,
	} {
		if got != http.StatusForbidden {
			t.Errorf("%s = %d, want %d", name, got, http.StatusForbidden)
		}
	}
	if s.recoveryKey == nil {
		t.Error("a refused request dropped the key")
	}
	s.close()
	if s.recoveryKey != nil {
		t.Error("the stopped run still holds the key")
	}
}

// firstSecretForms are the forms whose secret can be the first of the vault, each with its target and the
// credential it stores.
var firstSecretForms = []struct {
	name, target, credential string
	form                     func(t *testing.T, s *Server, cookie *http.Cookie) url.Values
}{
	{"credential", "/credentials/new", "book-reader", func(t *testing.T, s *Server, cookie *http.Cookie) url.Values {
		page := s.request(t, http.MethodGet, "/credentials/new?provider=book", s.addr, cookie, nil).Body.String()
		return url.Values{"provider": {"book"}, "name": {"book-reader"}, "storage": {"vault"},
			"cfgver": {extractHiddenValue(t, page, "cfgver")}, "secret_token-id": {"book-id"}, "secret_token-secret": {"book-secret"}}
	}},
	{"role", "/credentials/stored/role", "stored", func(t *testing.T, s *Server, cookie *http.Cookie) url.Values {
		page := s.request(t, http.MethodGet, "/credentials/stored", s.addr, cookie, nil).Body.String()
		return url.Values{"role": {"token-id"}, "value": {"book-id"}, "cfgver": {extractHiddenValue(t, page, "cfgver")}}
	}},
	{"payload", "/credentials/new/payload", "shared", func(t *testing.T, s *Server, cookie *http.Cookie) url.Values {
		return payloadCreateForm(t, s, cookie, url.Values{"storage": {"vault"}})
	}},
	{"connection", "/connections/new/review", "book-reader", createBookConnForm},
}

// firstSecretServer is a coupled run over v with the credential stored, whose secret is missing.
func firstSecretServer(t *testing.T, v *vault.Vault) (s *Server, cookie *http.Cookie, csrf string) {
	t.Helper()
	s, store, _, _ := newConnectionTestServer(t, v)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(cfg.SetCredential("stored", config.Credential{Provider: "book", Type: config.CredentialTypeVault}),
		store.Save(cfg)); err != nil {
		t.Fatal(err)
	}
	cookie, csrf = coupleAndApprove(t, s, nil)
	return s, cookie, csrf
}

func withFirstPassphrase(form url.Values) url.Values {
	form.Set("vault_passphrase", syntheticPassphrase)
	form.Set("vault_passphrase_confirm", syntheticPassphrase)
	return form
}

func TestAFirstSecretShowsTheRecoveryKey(t *testing.T) {
	for _, tt := range firstSecretForms {
		t.Run(tt.name, func(t *testing.T) {
			v := vaultAbsent(t)
			s, cookie, csrf := firstSecretServer(t, v)
			rec := s.postForm(t, tt.target, s.addr, cookie, "http://"+s.addr, csrf, withFirstPassphrase(tt.form(t, s, cookie)))
			key, next := keepRecoveryKey(t, s, cookie, csrf, rec.Header())
			if page := s.request(t, http.MethodGet, next, s.addr, cookie, nil); page.Code != http.StatusOK {
				t.Errorf("the page of the save %q = %d", next, page.Code)
			}
			if held, err := v.HasEntry(tt.credential); err != nil || !held {
				t.Fatalf("HasEntry() = %v, %v, want the first secret stored", held, err)
			}
			wantReset(t, v, key)
		})
	}
}

// A save that fails after it made the vault shows its page after the key, and one that makes no vault shows it at once.
func TestAFailedFirstSecretStillShowsTheRecoveryKey(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := firstSecretServer(t, v)
	r := &http.Request{PostForm: withFirstPassphrase(url.Values{}), Form: url.Values{}, Method: http.MethodPost, URL: &url.URL{Path: "/"}}
	answer := &heldAnswer{header: http.Header{}}
	refuse := func(w http.ResponseWriter) { http.Error(w, "nothing was saved", http.StatusConflict) }
	s.withNewVault(answer, r, refuse)
	if answer.code != http.StatusConflict || s.recoveryKeyWaits() {
		t.Fatalf("without a vault the save answers %d", answer.code)
	}
	answer = &heldAnswer{header: http.Header{}}
	s.withNewVault(answer, r, func(w http.ResponseWriter) {
		if err := v.Create(syntheticPassphrase); err != nil {
			t.Error(err)
		}
		refuse(w)
	})
	if answer.header.Get("Location") != s.path(recoveryKeyPath) {
		t.Fatalf("the save leads to %q, want the recovery key", answer.header.Get("Location"))
	}
	kept := s.postForm(t, recoveryKeyPath, s.addr, cookie, "http://"+s.addr, csrf, url.Values{"kept": {"1"}})
	if kept.Code != http.StatusConflict || !strings.Contains(kept.Body.String(), "nothing was saved") {
		t.Errorf("after the confirmation = %d %q, want the failure", kept.Code, kept.Body.String())
	}
}

// Without a recovery key the vault and the first secret stay, the page names the way to one, and the save goes on.
func TestAFailedRecoveryKeyLeavesTheVaultAndTheSecret(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := firstSecretServer(t, v)
	r := &http.Request{PostForm: withFirstPassphrase(url.Values{}), Form: url.Values{}, Method: http.MethodPost, URL: &url.URL{Path: "/"}}
	answer := &heldAnswer{header: http.Header{}}
	s.withNewVault(answer, r, func(w http.ResponseWriter) {
		// Another passphrase than the form has, so making the key fails.
		if err := v.Set("stored", "token-id", "book-id", func(string) (string, error) { return "another-passphrase", nil }); err != nil {
			t.Error(err)
		}
		s.redirect(w, r, "/credentials/stored")
	})
	if answer.header.Get("Location") != s.path(recoveryKeyPath) {
		t.Fatalf("the save leads to %q, want the page about the key", answer.header.Get("Location"))
	}
	page := s.request(t, http.MethodGet, recoveryKeyPath, s.addr, cookie, nil).Body.String()
	if shownRecoveryKey.MatchString(page) || !strings.Contains(page, "qconnect vault recovery-key create") {
		t.Error("the page does not say how to make a key later")
	}
	kept := s.postForm(t, recoveryKeyPath, s.addr, cookie, "http://"+s.addr, csrf, url.Values{})
	if kept.Header().Get("Location") != s.path("/credentials/stored") {
		t.Errorf("the way on = %d %q", kept.Code, kept.Header().Get("Location"))
	}
	if held, err := v.HasEntry("stored"); err != nil || !held {
		t.Errorf("HasEntry() = %v, %v, want the first secret", held, err)
	}
}

// A wrong passphrase names the way out only where the vault has a recovery key.
func TestAWrongPassphraseNamesTheRecoveryKey(t *testing.T) {
	v := encryptedTestVault(t)
	s, cookie, csrf := coupledServer(t, v, defaultTestAdminTimeout)
	const command = "qconnect vault passphrase --recovery-key"
	wrong := func() string {
		return s.postForm(t, "/admin", s.addr, cookie, "http://"+s.addr, csrf, url.Values{"passphrase": {"wrong"}}).Body.String()
	}
	if strings.Contains(wrong(), command) {
		t.Error("the page names a recovery key the vault does not have")
	}
	if _, err := v.NewRecoveryKey(syntheticPassphrase); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(wrong(), command) {
		t.Error("the page does not name the way out")
	}
	if strings.Contains(s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Body.String(), command) {
		t.Error("the overview names the way out before a wrong passphrase")
	}
}

// A file an earlier vault left behind does not take the recovery key of the new one away.
func TestAFirstSecretBesideALeftOverFileShowsTheRecoveryKey(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := firstSecretServer(t, v)
	if err := errors.Join(os.MkdirAll(v.Dir(), 0o700),
		os.WriteFile(filepath.Join(v.Dir(), "secrets.age"), []byte("left over"), 0o600)); err != nil {
		t.Fatal(err)
	}
	tt := firstSecretForms[0]
	rec := s.postForm(t, tt.target, s.addr, cookie, "http://"+s.addr, csrf, withFirstPassphrase(tt.form(t, s, cookie)))
	key, _ := keepRecoveryKey(t, s, cookie, csrf, rec.Header())
	wantReset(t, v, key)
}

// The form of the first start sent twice at once leads to the one key both times.
func TestTheFirstVaultFormSentTwiceLeadsToTheKey(t *testing.T) {
	s, _, _, _ := newConnectionTestServer(t, vaultAbsent(t))
	cookie, csrf := coupleAndApprove(t, s, nil)
	locations := make([]string, 2)
	var sent sync.WaitGroup
	for i := range locations {
		sent.Go(func() {
			locations[i] = s.postForm(t, firstVaultPath, s.addr, cookie, "http://"+s.addr, csrf,
				firstVaultForm(syntheticPassphrase, syntheticPassphrase)).Header().Get("Location")
		})
	}
	sent.Wait()
	for _, got := range locations {
		if got != s.path(recoveryKeyPath) {
			t.Errorf("a form leads to %q, want the recovery key", got)
		}
	}
	if s.RecoveryKeyLost() {
		t.Error("the key counts as lost during the run")
	}
	s.close()
	if !s.RecoveryKeyLost() {
		t.Error("the ended run does not tell that the key was not confirmed")
	}
}
