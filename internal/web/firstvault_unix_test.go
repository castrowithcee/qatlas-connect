//go:build linux || darwin

package web

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Setting up the vault hands it to a vault process. Here a process of a deleted vault still answers in its
// place, so the hand-off fails: the guided setup follows all the same, and the overview names the way out once.
func TestCreateFirstVaultHandsItToAVaultProcess(t *testing.T) {
	dir := t.TempDir()
	if err := vault.New(dir).Encrypt("an-earlier-passphrase"); err != nil {
		t.Fatal(err)
	}
	serveVaultProcess(t, dir, "an-earlier-passphrase")
	if err := os.RemoveAll(vault.New(dir).Dir()); err != nil {
		t.Fatal(err)
	}

	v := vault.New(dir)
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
