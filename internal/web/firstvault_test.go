package web

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// unreadableTestVault has a document whose key is gone.
func unreadableTestVault(t *testing.T) *vault.Vault {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, vault.DirName)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "secrets.age"), []byte("not an age file"), 0o600); err != nil {
		t.Fatal(err)
	}
	return vault.New(dir)
}

func firstVaultForm(first, second string) url.Values {
	return url.Values{"passphrase": {first}, "passphrase_confirm": {second}}
}

func wantNoVault(t *testing.T, v *vault.Vault) {
	t.Helper()
	if missing, err := v.Missing(); err != nil || !missing {
		t.Fatalf("Missing = %v, %v, want no vault", missing, err)
	}
}

func TestFirstStartLeadsToTheVaultPage(t *testing.T) {
	s, cookie, _ := coupledServer(t, vaultAbsent(t), defaultTestAdminTimeout)

	first := s.request(t, http.MethodGet, "/", s.addr, cookie, nil)
	if first.Code != http.StatusSeeOther || first.Header().Get("Location") != s.path(firstVaultPath) {
		t.Fatalf("first view = %d %q, want the vault page", first.Code, first.Header().Get("Location"))
	}
	page := s.request(t, http.MethodGet, firstVaultPath, s.addr, cookie, nil)
	if page.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the vault page may be cached")
	}
	for _, want := range []string{"recovery key", "If you lose both", `type="password" name="passphrase"`,
		`name="passphrase_confirm" autocomplete="new-password"`, ">Later</a>"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

// "Later" leads to the overview, which names the step and does not redirect again; a new run does.
func TestFirstVaultLater(t *testing.T) {
	v := vaultAbsent(t)
	for run := range 2 {
		s, cookie, _ := coupledServer(t, v, defaultTestAdminTimeout)
		if code := s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Code; code != http.StatusSeeOther {
			t.Fatalf("run %d: first view = %d, want the redirect", run, code)
		}
		for range 2 {
			overview := s.request(t, http.MethodGet, "/", s.addr, cookie, nil)
			body := overview.Body.String()
			if overview.Code != http.StatusOK || !strings.Contains(body, `/vault/new">Set up the vault</a>`) {
				t.Fatalf("run %d: overview = %d without the next step: %s", run, overview.Code, body)
			}
			if strings.Index(body, `id="next"`) > strings.Index(body, `id="providers"`) {
				t.Fatal("the next step is not first")
			}
		}
	}
	wantNoVault(t, v)
}

func TestCreateFirstVault(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := coupledServer(t, v, defaultTestAdminTimeout)

	rec := s.postForm(t, firstVaultPath, s.addr, cookie, "http://"+s.addr, csrf,
		firstVaultForm(syntheticPassphrase, syntheticPassphrase))
	if rec.Code != http.StatusSeeOther || savedLocation(rec) != s.path("/connections/new") {
		t.Fatalf("create = %d %q, want the guided setup: %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if state, err := v.State(); err != nil || state != vault.StateUnlocked {
		t.Fatalf("state = %v, %v, want an unlocked encrypted vault", state, err)
	}
	if err := v.VerifyPassphrase(syntheticPassphrase); err != nil {
		t.Fatalf("VerifyPassphrase: %v", err)
	}
	s.mu.Lock()
	active := s.admin.Active()
	s.mu.Unlock()
	if !active {
		t.Fatal("no admin approval after setting up the vault")
	}
}

func TestFirstVaultRefusesEmptyAndUnequal(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := coupledServer(t, v, defaultTestAdminTimeout)
	for _, tc := range []struct{ first, second, hint string }{
		{"", "", "Type a passphrase twice."},
		{syntheticPassphrase, "", "did not match"},
		{syntheticPassphrase, syntheticPassphrase + "x", "did not match"},
	} {
		rec := s.postForm(t, firstVaultPath, s.addr, cookie, "http://"+s.addr, csrf, firstVaultForm(tc.first, tc.second))
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, tc.hint) || !strings.Contains(body, `name="passphrase_confirm"`) {
			t.Fatalf("status = %d, want the form with %q: %s", rec.Code, tc.hint, body)
		}
		if strings.Contains(body, syntheticPassphrase) {
			t.Fatal("the page repeats the passphrase")
		}
		wantNoVault(t, v)
	}
}

func TestFirstVaultIsGuarded(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := coupledServer(t, v, defaultTestAdminTimeout)
	origin := "http://" + s.addr
	form := firstVaultForm(syntheticPassphrase, syntheticPassphrase)
	big := firstVaultForm(strings.Repeat("a", maxAdminFormBytes), "")

	for name, got := range map[string]int{
		"uncoupled page":   s.request(t, http.MethodGet, firstVaultPath, s.addr, nil, nil).Code,
		"uncoupled submit": s.postForm(t, firstVaultPath, s.addr, nil, origin, csrf, form).Code,
		"no token":         s.postForm(t, firstVaultPath, s.addr, cookie, origin, "", form).Code,
		"wrong token":      s.postForm(t, firstVaultPath, s.addr, cookie, origin, "wrong", form).Code,
		"no origin":        s.postForm(t, firstVaultPath, s.addr, cookie, "", csrf, form).Code,
		"other origin":     s.postForm(t, firstVaultPath, s.addr, cookie, "http://example.test", csrf, form).Code,
	} {
		if got != http.StatusForbidden {
			t.Errorf("%s = %d, want %d", name, got, http.StatusForbidden)
		}
	}
	if got := s.postForm(t, firstVaultPath, s.addr, cookie, origin, csrf, big).Code; got != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized = %d, want %d", got, http.StatusRequestEntityTooLarge)
	}
	wantNoVault(t, v)
}

func TestFirstVaultSubmittedTwiceAtOnce(t *testing.T) {
	v := vaultAbsent(t)
	s, cookie, csrf := coupledServer(t, v, defaultTestAdminTimeout)
	bodies := make([]string, 2)
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			rec := s.postForm(t, firstVaultPath, s.addr, cookie, "http://"+s.addr, csrf,
				firstVaultForm(syntheticPassphrase, syntheticPassphrase))
			codes[i], bodies[i] = rec.Code, rec.Body.String()
		})
	}
	wg.Wait()
	if codes[0] == http.StatusSeeOther {
		codes[0], codes[1], bodies[0] = codes[1], codes[0], bodies[1]
	}
	if codes[0] != http.StatusOK || codes[1] != http.StatusSeeOther || !strings.Contains(bodies[0], "A vault already exists") {
		t.Fatalf("codes = %v, want one vault and one report of it: %s", codes, bodies[0])
	}
}

// With any vault, encrypted or not, readable or not, nothing of the first start appears.
func TestExistingVaultHidesTheFirstStart(t *testing.T) {
	dir := t.TempDir()
	vaulttest.Unencrypted(t, dir)
	unencrypted := vault.New(dir)
	for name, v := range map[string]*vault.Vault{
		"encrypted": encryptedTestVault(t), "unencrypted": unencrypted,
		"unreadable": unreadableTestVault(t), "none configured": nil,
	} {
		s, cookie, _ := coupledServer(t, v, defaultTestAdminTimeout)
		overview := s.request(t, http.MethodGet, "/", s.addr, cookie, nil)
		if overview.Code != http.StatusOK || strings.Contains(overview.Body.String(), "Set up the vault") {
			t.Errorf("%s: overview = %d, want no first start", name, overview.Code)
		}
		page := s.request(t, http.MethodGet, firstVaultPath, s.addr, cookie, nil)
		if page.Code != http.StatusSeeOther || page.Header().Get("Location") != s.path("/") {
			t.Errorf("%s: page = %d, want the overview", name, page.Code)
		}
	}
}
