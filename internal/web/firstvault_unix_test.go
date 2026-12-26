//go:build linux || darwin

package web

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// vaultWithoutHandOff is a vault that does not exist yet, in whose place the process of a deleted one still
// answers, so that handing the new vault to a process fails.
func vaultWithoutHandOff(t *testing.T) *vault.Vault {
	t.Helper()
	dir := t.TempDir()
	if err := vault.New(dir).Encrypt("an-earlier-passphrase"); err != nil {
		t.Fatal(err)
	}
	serveVaultProcess(t, dir, "an-earlier-passphrase")
	if err := os.RemoveAll(vault.New(dir).Dir()); err != nil {
		t.Fatal(err)
	}
	return vault.New(dir)
}

// Setting up the vault hands it to a vault process. Here the hand-off fails: the guided setup follows all the same, and the overview names the way out once.
func TestCreateFirstVaultHandsItToAVaultProcess(t *testing.T) {
	v := vaultWithoutHandOff(t)
	s, _, _, _ := newCredentialTestServer(t, v)
	cookie, csrf := coupleAndApprove(t, s, nil)
	rec := s.postForm(t, firstVaultPath, s.addr, cookie, "http://"+s.addr, csrf,
		firstVaultForm(syntheticPassphrase, syntheticPassphrase))
	if rec.Code != http.StatusSeeOther || savedLocation(rec) != s.path("/connections/new") {
		t.Fatalf("create = %d %q, want the guided setup", rec.Code, rec.Header().Get("Location"))
	}
	const want = "no vault process started"
	if page := s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Body.String(); !strings.Contains(page, want) {
		t.Errorf("the overview does not say that %s:\n%s", want, page)
	}
	if page := s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Body.String(); strings.Contains(page, want) {
		t.Error("the warning shows twice")
	}
}

// Every form whose secret creates the vault hands it to a vault process. Here the hand-off fails: the secret
// stays, and the page of the save says that calls find the vault locked.
func TestAVaultMadeByAFirstSecretIsHandedToAVaultProcess(t *testing.T) {
	const want = "no vault process started"
	for _, tt := range []struct {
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
	} {
		t.Run(tt.name, func(t *testing.T) {
			v := vaultWithoutHandOff(t)
			s, store, _, _ := newConnectionTestServer(t, v)
			cfg, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(cfg.SetCredential("stored", config.Credential{Provider: "book", Type: config.CredentialTypeVault}),
				store.Save(cfg)); err != nil {
				t.Fatal(err)
			}
			cookie, csrf := coupleAndApprove(t, s, nil)
			form := tt.form(t, s, cookie)
			form.Set("vault_passphrase", syntheticPassphrase)
			form.Set("vault_passphrase_confirm", syntheticPassphrase)
			rec := s.postForm(t, tt.target, s.addr, cookie, "http://"+s.addr, csrf, form)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("save = %d, body: %s", rec.Code, rec.Body.String())
			}
			if held, err := v.HasEntry(tt.credential); err != nil || !held {
				t.Fatalf("HasEntry() = %v, %v, want the first secret stored", held, err)
			}
			page := s.request(t, http.MethodGet, rec.Header().Get("Location"), s.addr, cookie, nil).Body.String()
			if !strings.Contains(page, want) {
				t.Errorf("the page of the save does not say that %s:\n%s", want, page)
			}
		})
	}
}

// A save into a vault that already exists hands nothing over: it leaves the vault to whoever holds it.
func TestASecretOfAnExistingVaultStartsNoVaultProcess(t *testing.T) {
	v := vaultWithoutHandOff(t)
	if err := v.Create(syntheticPassphrase); err != nil {
		t.Fatal(err)
	}
	s, _, _, _ := newConnectionTestServer(t, v)
	cookie, csrf := coupleAndApprove(t, s, v)
	rec := s.postForm(t, "/connections/new/review", s.addr, cookie, "http://"+s.addr, csrf, createBookConnForm(t, s, cookie))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save = %d, body: %s", rec.Code, rec.Body.String())
	}
	page := s.request(t, http.MethodGet, rec.Header().Get("Location"), s.addr, cookie, nil).Body.String()
	if strings.Contains(page, "vault process") {
		t.Errorf("the page of the save tells of a vault process:\n%s", page)
	}
}
