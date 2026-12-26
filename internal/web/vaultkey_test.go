package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// stubVaultProcess makes the vault process of s answer with the last value of the returned setter. It comes
// before the unlock, since it starts a new hold on the key.
func stubVaultProcess(s *Server, v *vault.Vault, status vaultproc.Status, err error) (set func(vaultproc.Status, error)) {
	var mu sync.Mutex
	s.key = manage.NewKeyHold(v, func() time.Time { return s.now() }, func(context.Context) (vaultproc.Status, error) {
		mu.Lock()
		defer mu.Unlock()
		return status, err
	})
	return func(st vaultproc.Status, e error) {
		mu.Lock()
		status, err = st, e
		mu.Unlock()
	}
}

// approvedWebServer returns a server whose vault this run unlocked itself and whose admin approval is
// active, with a vault process that answers as given until set changes it.
func approvedWebServer(t *testing.T, status vaultproc.Status, err error) (s *Server, v *vault.Vault, cookie *http.Cookie, csrf string, set func(vaultproc.Status, error)) {
	t.Helper()
	v = encryptedTestVault(t)
	v.Forget()
	s, cookie, csrf = coupledServer(t, v, time.Hour)
	set = stubVaultProcess(s, v, status, err)
	if err := s.VerifyAndGrantAdmin(syntheticPassphrase); err != nil {
		t.Fatalf("grant: %v", err)
	}
	return s, v, cookie, csrf, set
}

func wantEnded(t *testing.T, s *Server, v *vault.Vault, cookie *http.Cookie, csrf string) {
	t.Helper()
	if state, err := v.State(); err != nil || state != vault.StateLocked {
		t.Fatalf("vault state = %v, %v, want locked", state, err)
	}
	s.mu.Lock()
	active := s.adminActiveLocked()
	s.mu.Unlock()
	if active {
		t.Fatal("admin approval still active")
	}
	var calls int
	rec := recordHandler(s.withAdminGuard(testMutation(&calls)), http.MethodPost, "/mutate", s.addr, cookie, "http://"+s.addr, url.Values{"csrf": {csrf}})
	if rec.Code != http.StatusForbidden || calls != 0 {
		t.Fatalf("mutation status = %d, calls = %d, want 403 and 0", rec.Code, calls)
	}
	page := s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Body.String()
	if !strings.Contains(page, "Vault passphrase") {
		t.Fatal("overview does not ask for the passphrase again")
	}
}

// A vault process the run saw ends: the run forgets its key and ends the approval.
func TestWebForgetsKeyWhenVaultProcessEnds(t *testing.T) {
	s, v, cookie, csrf, set := approvedWebServer(t, vaultproc.Status{PID: 4242}, nil)

	s.enforceVaultRule(context.Background()) // sees the process
	if state, _ := v.State(); state != vault.StateUnlocked {
		t.Fatal("a running vault process locked the vault")
	}
	set(vaultproc.Status{}, vaultproc.ErrNotRunning)
	s.request(t, http.MethodGet, "/", s.addr, cookie, nil) // any request applies the rule
	wantEnded(t, s, v, cookie, csrf)
}

// After a lock elsewhere the connection test reports the vault as locked instead of using the key.
func TestWebConnectionTestAfterALockElsewhere(t *testing.T) {
	v := encryptedTestVault(t)
	v.Forget()
	var srv *Server
	tester := Tester(func(ctx context.Context, name string) (provider.Class, string, error) {
		cfg, err := srv.loadConfig()
		if err != nil {
			return "", "", err
		}
		resolved, err := cfg.Resolve(name, "")
		if err != nil {
			return "", "", err
		}
		return provider.ClassOK, "", srv.secrets.Usable(ctx, resolved)
	})
	s, store, _, _ := newConnectionTestServer(t, v, tester)
	srv = s
	set := stubVaultProcess(s, v, vaultproc.Status{PID: 4242}, nil)
	seedVaultConnection(t, store, "book-conn")
	cookie, csrf := coupleAndApprove(t, s, v)
	test := func() string {
		return s.postForm(t, "/connections/book-conn/test", s.addr, cookie, "http://"+s.addr, csrf, url.Values{}).Body.String()
	}
	if body := test(); strings.Contains(body, "locked") {
		t.Fatalf("test before the lock:\n%s", body)
	}
	set(vaultproc.Status{}, vaultproc.ErrNotRunning)
	if body := test(); !strings.Contains(body, "Connection test could not run") || !strings.Contains(body, "locked") {
		t.Fatalf("test after the lock does not report the locked vault:\n%s", body)
	}
}

// A lock during one write ends the approval before the next write that waited for it.
func TestWebWaitingWriteIsRefusedAfterALock(t *testing.T) {
	s, _, cookie, csrf, set := approvedWebServer(t, vaultproc.Status{PID: 4242}, nil)
	s.enforceVaultRule(context.Background())
	s.writeMu.Lock()
	var calls int
	done := make(chan int, 1)
	go func() {
		done <- recordHandler(s.withAdminGuard(testMutation(&calls)), http.MethodPost, "/mutate", s.addr, cookie, "http://"+s.addr, url.Values{"csrf": {csrf}}).Code
	}()
	set(vaultproc.Status{}, vaultproc.ErrNotRunning)
	s.writeMu.Unlock()
	if code := <-done; code != http.StatusForbidden || calls != 0 {
		t.Fatalf("waiting write: status %d, calls %d, want 403 and 0", code, calls)
	}
}

// seedVaultConnection saves a connection that reads a vault credential.
func seedVaultConnection(t *testing.T, store *config.Store, name string) {
	t.Helper()
	seedBookConnection(t, store, name)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.SetCredential("book-reader", config.Credential{Provider: "book", Type: config.CredentialTypeVault}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

// No vault process was seen: the maximum unlock duration ends the key.
func TestWebForgetsKeyAtMaxUnlock(t *testing.T) {
	s, v, cookie, csrf, _ := approvedWebServer(t, vaultproc.Status{}, vaultproc.ErrNotRunning)
	settings, e := v.Settings()
	if e != nil {
		t.Fatal(e)
	}
	settings.MaxUnlock = time.Hour
	if e := v.SetSettings(settings); e != nil {
		t.Fatal(e)
	}
	s.enforceVaultRule(context.Background())
	if state, _ := v.State(); state != vault.StateUnlocked {
		t.Fatal("key forgotten before the maximum unlock duration")
	}
	s.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	s.enforceVaultRule(context.Background())
	wantEnded(t, s, v, cookie, csrf)
}

// Without a lock the session runs as before, and a write in flight keeps its key.
func TestWebKeepsKeyWithoutLock(t *testing.T) {
	s, v, _, _, set := approvedWebServer(t, vaultproc.Status{PID: 4242}, nil)
	s.enforceVaultRule(context.Background())
	s.enforceVaultRule(context.Background())
	set(vaultproc.Status{}, vaultproc.ErrNotRunning)
	s.writeMu.Lock()
	s.enforceVaultRule(context.Background())
	s.writeMu.Unlock()
	if state, _ := v.State(); state != vault.StateUnlocked {
		t.Fatal("key forgotten during a write")
	}
	s.mu.Lock()
	active := s.adminActiveLocked()
	s.mu.Unlock()
	if !active {
		t.Fatal("approval ended during a write")
	}
}

// The periodic check ends the key without a request, and Run leaves no goroutine behind.
func TestWebPeriodicCheck(t *testing.T) {
	old := vaultCheckInterval
	vaultCheckInterval = 5 * time.Millisecond
	t.Cleanup(func() { vaultCheckInterval = old })
	s, v, _, _, set := approvedWebServer(t, vaultproc.Status{PID: 4242}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	time.Sleep(50 * time.Millisecond) // sees the process
	set(vaultproc.Status{}, vaultproc.ErrNotRunning)
	deadline := time.Now().Add(5 * time.Second)
	for state, _ := v.State(); state != vault.StateLocked; state, _ = v.State() {
		if time.Now().After(deadline) {
			t.Fatal("periodic check did not forget the key")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}
