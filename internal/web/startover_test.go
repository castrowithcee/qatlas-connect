package web

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const nextPassphrase = "synthetic-next-passphrase"

// lostVaultRun is a coupled browser of a run over a locked vault, whose credential "kept" stores its secret there.
type lostVaultRun struct {
	t      *testing.T
	s      *Server
	cookie *http.Cookie
	csrf   string
	dir    string
}

func newLostVaultRun(t *testing.T) *lostVaultRun {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	store := config.NewStore(path, wikiCatalog{})
	cfg := store.New()
	if err := cfg.SetCredential("kept", config.Credential{Provider: "wiki", Type: config.CredentialTypeVault}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	offer := func(string) (string, error) { return syntheticPassphrase, nil }
	if err := vault.New(dir).Set("kept", "token-id", "synthetic-kept", offer); err != nil {
		t.Fatal(err)
	}
	return runOver(t, dir)
}

// runOver starts another run over the same files.
func runOver(t *testing.T, dir string) *lostVaultRun {
	t.Helper()
	red, v := &redact.Redactor{}, vault.New(dir)
	resolver := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, red)
	resolver.WithVault(v, nil)
	svc := manage.New(config.NewStore(filepath.Join(dir, "config.yaml"), wikiCatalog{}), resolver, connlog.SurfaceWeb, red).
		WithVaultProcessSupport(false)
	s, err := New(fixedOverview(testOverview()), v, svc, resolver, red, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	r := &lostVaultRun{t: t, s: s, dir: dir}
	r.cookie, r.csrf = coupleAndApprove(t, s, nil)
	return r
}

func (r *lostVaultRun) get(target string) (page, location string) {
	r.t.Helper()
	rec := r.s.request(r.t, http.MethodGet, target, r.s.addr, r.cookie, nil)
	return rec.Body.String(), rec.Header().Get("Location")
}

func (r *lostVaultRun) post(target string, form url.Values) (page, location string) {
	r.t.Helper()
	rec := r.s.postForm(r.t, target, r.s.addr, r.cookie, "http://"+r.s.addr, r.csrf, form)
	for _, passphrase := range []string{nextPassphrase, syntheticPassphrase} {
		if strings.Contains(rec.Body.String()+headersText(rec), passphrase) {
			r.t.Error("an answer carries a passphrase")
		}
	}
	return rec.Body.String(), rec.Header().Get("Location")
}

// agree confirms the question and returns the form of the new passphrase.
func (r *lostVaultRun) agree() url.Values {
	r.t.Helper()
	page, _ := r.post(startOverPath, url.Values{"agree": {"1"}})
	return url.Values{"agreed": {extractHiddenValue(r.t, page, "agreed")}, "passphrase": {nextPassphrase},
		"passphrase_confirm": {nextPassphrase}}
}

func (r *lostVaultRun) files() map[string]string {
	r.t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(r.dir, func(path string, e fs.DirEntry, err error) error {
		// Any look at the vault may make a lock file.
		if err != nil || e.IsDir() || strings.HasSuffix(path, ".lock") {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return files
}

func (r *lostVaultRun) opens(passphrase string) bool {
	return vault.New(r.dir).VerifyPassphrase(passphrase) == nil
}

// moved leaves the vault as a start over cut short after it moved names does.
func (r *lostVaultRun) moved(names ...string) {
	r.t.Helper()
	at := vault.New(r.dir).Dir()
	part := filepath.Join(at, ".earlier.part")
	if err := os.MkdirAll(part, 0o700); err != nil {
		r.t.Fatal(err)
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(at, name), filepath.Join(part, name)); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *lostVaultRun) plainCopy() string {
	r.t.Helper()
	path := filepath.Join(r.dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("synthetic"), 0o600)); err != nil {
		r.t.Fatal(err)
	}
	return path
}

func wantIn(t *testing.T, page string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(page, text) {
			t.Errorf("the page does not say %q:\n%s", text, page)
		}
	}
}

// From the passphrase form the way leads over the question and the new passphrase to what is kept and missing. Only
// then comes the recovery key, and the unencrypted copies the page named go.
func TestStartOverWithAnEmptyVault(t *testing.T) {
	r := newLostVaultRun(t)
	copied := r.plainCopy()
	cfg, _ := os.ReadFile(filepath.Join(r.dir, "config.yaml"))
	overview, _ := r.get("/")
	wantIn(t, overview, `/vault/start-over">Passphrase and recovery key lost?`)
	question, _ := r.get(startOverPath)
	wantIn(t, question, "every password and key in the vault", "your services and connections", "Cancel, change nothing")
	if strings.Contains(question, "--recovery-key") {
		t.Error("the page names a recovery key the vault does not have")
	}

	form := r.agree()
	if _, location := r.post(startOverPassphrasePath, form); location != r.s.path(startOverPath) {
		t.Fatalf("the new passphrase leads to %q", location)
	}
	folders := vault.New(r.dir).EarlierVaults()
	if len(folders) != 1 {
		t.Fatalf("folders %v, want one", folders)
	}
	if now, _ := os.ReadFile(filepath.Join(r.dir, "config.yaml")); string(now) != string(cfg) {
		t.Error("the configuration changed")
	}
	if r.opens(syntheticPassphrase) || !r.opens(nextPassphrase) || !r.s.adminActive() {
		t.Error("the new passphrase does not count")
	}
	result, _ := r.get(startOverPath)
	wantIn(t, result, folders[0], "<li>kept</li>", "qconnect config import", copied, "also in another window or a terminal")

	r.wantReadBeforeTheKey(form, copied)
	_, location := r.post(startOverGoOnPath, url.Values{"taken": {"1"}})
	key, next := keepRecoveryKey(t, r.s, r.cookie, r.csrf, http.Header{"Location": {location}})
	if next != r.s.path("/") {
		t.Errorf("after the recovery key comes %q", next)
	}
	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("the copy: %v, want it gone", err)
	}
	wantReset(t, vault.New(r.dir), key)
}

// wantReadBeforeTheKey fails unless every page, the forms sent again, the new passphrase and a confirmation without
// the tick all leave the recovery key unmade and the copy where it is.
func (r *lostVaultRun) wantReadBeforeTheKey(form url.Values, copied string) {
	r.t.Helper()
	for _, target := range []string{"/", "/credentials/new", firstVaultPath} {
		if _, location := r.get(target); location != r.s.path(startOverPath) {
			r.t.Errorf("%s leads to %q before the result was read", target, location)
		}
	}
	r.post(startOverPassphrasePath, form)
	r.post(startOverPath, url.Values{"agree": {"1"}})
	r.post("/admin", url.Values{"passphrase": {nextPassphrase}})
	page, _ := r.post(startOverGoOnPath, url.Values{})
	wantIn(r.t, page, "then tick the box")
	if _, err := os.Stat(copied); err != nil || r.s.vault.HasRecoveryKey() || r.s.recoveryKeyWaits() {
		r.t.Errorf("the recovery key is made or the copy gone before the result was read: %v", err)
	}
	if len(vault.New(r.dir).EarlierVaults()) != 1 {
		r.t.Error("a form sent twice starts over twice")
	}
}

// Without the tick, without a confirmed question, with an empty or two different passphrases, nothing changes.
func TestStartOverRefusedChangesNothing(t *testing.T) {
	r := newLostVaultRun(t)
	before := r.files()
	page, _ := r.post(startOverPath, url.Values{})
	wantIn(t, page, "Nothing was changed")
	unasked := url.Values{"passphrase": {nextPassphrase}, "passphrase_confirm": {nextPassphrase}}
	for _, agreed := range []string{"", "1", "guessed"} {
		unasked.Set("agreed", agreed)
		if _, location := r.post(startOverPassphrasePath, unasked); location != r.s.path(startOverPath) {
			t.Errorf("a passphrase without the question leads to %q", location)
		}
	}
	form := r.agree()
	for second, want := range map[string]string{"": "Type a passphrase twice", "synthetic-other": "did not match"} {
		form.Set("passphrase", second)
		form.Set("passphrase_confirm", "")
		page, _ := r.post(startOverPassphrasePath, form)
		wantIn(t, page, want, `name="passphrase_confirm"`)
	}
	if !maps.Equal(r.files(), before) || r.s.startOverWaits() {
		t.Error("something changed")
	}

	// A vault another window made since is not the one the person agreed to lose.
	form = r.agree()
	if _, err := vault.New(r.dir).StartOver("synthetic-other", func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	r.post(startOverPassphrasePath, form)
	if !r.opens("synthetic-other") {
		t.Error("the vault made meanwhile was set aside")
	}
}

// Only the coupled browser gets anywhere, with the origin and the form value of its own pages.
func TestStartOverIsGuarded(t *testing.T) {
	r := newLostVaultRun(t)
	before := r.files()
	origin := "http://" + r.s.addr
	stranger := &http.Cookie{Name: sessionCookieName, Value: "another-session"}
	form := r.agree()
	form.Set("agree", "1")
	for _, target := range []string{startOverPath, startOverPassphrasePath, startOverGoOnPath} {
		for name, got := range map[string]int{
			"uncoupled":     r.s.postForm(t, target, r.s.addr, nil, origin, r.csrf, form).Code,
			"other session": r.s.postForm(t, target, r.s.addr, stranger, origin, r.csrf, form).Code,
			"no token":      r.s.postForm(t, target, r.s.addr, r.cookie, origin, "", form).Code,
			"wrong token":   r.s.postForm(t, target, r.s.addr, r.cookie, origin, "wrong", form).Code,
			"no origin":     r.s.postForm(t, target, r.s.addr, r.cookie, "", r.csrf, form).Code,
			"other origin":  r.s.postForm(t, target, r.s.addr, r.cookie, "http://example.test", r.csrf, form).Code,
			"other host":    r.s.postForm(t, target, "example.test", r.cookie, origin, r.csrf, form).Code,
		} {
			if got != http.StatusForbidden {
				t.Errorf("%s %s = %d, want %d", name, target, got, http.StatusForbidden)
			}
		}
	}
	for name, cookie := range map[string]*http.Cookie{"uncoupled": nil, "other session": stranger} {
		if got := r.s.request(t, http.MethodGet, startOverPath, r.s.addr, cookie, nil).Code; got != http.StatusForbidden {
			t.Errorf("%s page = %d", name, got)
		}
	}
	if r.s.requestWith(r.cookie, startOverPassphrasePath).Code == http.StatusOK || !maps.Equal(r.files(), before) {
		t.Error("something changed")
	}
}

// A start over that was cut short leads from the overview, the passphrase and the first start to its end.
func TestAnInterruptedStartOverIsFinishedInTheBrowser(t *testing.T) {
	finish := func(t *testing.T, r *lostVaultRun) {
		t.Helper()
		page, _ := r.get(startOverPath)
		wantIn(t, page, "Finish starting over", "The old vault is not lost")
		r.post(startOverPassphrasePath, r.agree())
		folders := vault.New(r.dir).EarlierVaults()
		page, _ = r.get(startOverPath)
		if len(folders) != 1 || !strings.Contains(page, folders[0]) || !r.opens(nextPassphrase) {
			t.Errorf("folders %v, want the one of the old vault named:\n%s", folders, page)
		}
	}
	t.Run("in part", func(t *testing.T) {
		r := newLostVaultRun(t)
		r.moved("recipient")
		overview, _ := r.get("/")
		wantIn(t, overview, `/vault/start-over">Finish starting over</a>`)
		if _, location := r.post("/admin", url.Values{"passphrase": {syntheticPassphrase}}); location != r.s.path(startOverPath) {
			t.Errorf("the passphrase leads to %q", location)
		}
		finish(t, r)
	})
	t.Run("whole", func(t *testing.T) {
		r := newLostVaultRun(t)
		r.moved("recipient", "secrets.age", "key.age")
		if _, location := r.get("/"); location != r.s.path(firstVaultPath) {
			t.Fatalf("the first view leads to %q", location)
		}
		if _, location := r.get(firstVaultPath); location != r.s.path(startOverPath) {
			t.Fatalf("the first start leads to %q", location)
		}
		finish(t, r)
	})
}

// A failure keeps the vault, says why, ends the approval and asks the question again.
func TestAFailedStartOverKeepsTheVault(t *testing.T) {
	r := newLostVaultRun(t)
	if err := r.s.VerifyAndGrantAdmin(syntheticPassphrase); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault.New(r.dir).Dir(), ".earlier.part"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	form := r.agree()
	page, _ := r.post(startOverPassphrasePath, form)
	wantIn(t, page, "Starting over did not work", ".earlier.part", `name="agree"`)
	if r.s.adminActive() || r.s.startOverWaits() || r.s.startOverAgreed(form.Get("agreed")) || !r.opens(syntheticPassphrase) {
		t.Error("something of the attempt is left")
	}
}

// The question sends a person with a recovery key to it first.
func TestStartOverNamesTheRecoveryKeyFirst(t *testing.T) {
	r := newLostVaultRun(t)
	if _, err := vault.New(r.dir).NewRecoveryKey(syntheticPassphrase); err != nil {
		t.Fatal(err)
	}
	page, _ := r.get(startOverPath)
	wantIn(t, page, "qconnect vault passphrase --recovery-key", "you lose nothing")
}

// A consent started with an approval for the old vault stores nothing any more, neither one that waits nor one whose
// answer is just being taken.
func TestStartOverEndsAConsentUnderWay(t *testing.T) {
	v := encryptedTestVault(t)
	f := newWebConsentFixture(t, v, defaultTestAdminTimeout)
	link := f.start(t)
	f.s.mu.Lock()
	grant, ok := f.s.adminGrantLocked()
	f.s.mu.Unlock()
	if !ok || !grant.holds() {
		t.Fatal("no approval before")
	}
	f.s.writeMu.Lock()
	err := f.s.runStartOver(nextPassphrase)
	f.s.writeMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if grant.holds() {
		t.Error("the approval for the old vault still holds")
	}
	page := f.s.request(t, http.MethodGet, startOverPath, f.s.addr, f.cookie, nil).Body.String()
	wantIn(t, page, "The consent of cred that was under way ended")
	if back := f.back(t, http.MethodGet, f.s.addr, answer(link)); back.Code != http.StatusGone || f.storedRefresh(t) != "" {
		t.Errorf("the answer of the old consent = %d", back.Code)
	}
}

// A path, a name and a failure are data: markup is escaped and control characters go.
func TestWhatStartOverShowsIsSafe(t *testing.T) {
	r := newLostVaultRun(t)
	bad := "<b>a</b>\x1b[31m\u202e"
	r.s.startOver.told = &startedOver{consent: bad, done: manage.StartedOver{Folders: []string{bad},
		Credentials: []string{bad}, PlainCopies: []string{bad}, Warning: bad}}
	page, _ := r.get(startOverPath)
	if strings.Contains(page, "<b>") || strings.ContainsAny(page, "\x1b\u202e") || strings.Count(page, "&lt;b&gt;") != 5 {
		t.Errorf("the page shows data as it is:\n%q", page)
	}
}

// No form makes the new vault past an interrupted start over: neither the first start nor a first secret, which both
// lead to the question before anything is stored. A save that needs no vault goes on.
func TestNoFormMakesAVaultPastAnInterruptedStartOver(t *testing.T) {
	r := newLostVaultRun(t)
	r.plainCopy()
	page, _ := r.get("/credentials/kept")
	r.moved("recipient", "secrets.age", "key.age")
	before := r.files()
	secret := url.Values{"role": {"token-id"}, "value": {"synthetic-first"}, "cfgver": {extractHiddenValue(t, page, "cfgver")},
		"vault_passphrase": {nextPassphrase}, "vault_passphrase_confirm": {nextPassphrase}}
	for target, form := range map[string]url.Values{
		firstVaultPath:           firstVaultForm(nextPassphrase, nextPassphrase),
		"/credentials/kept/role": secret,
	} {
		_, location := r.post(target, form)
		if !strings.HasPrefix(location, r.s.path(startOverPath)) {
			t.Errorf("%s leads to %q, want the question", target, location)
			continue
		}
		page, _ := r.get(strings.TrimPrefix(location, r.s.path("")))
		wantIn(t, page, "Nothing was saved", "Finish starting over")
	}
	if !maps.Equal(r.files(), before) {
		t.Error("something was stored")
	}
	saved := false
	req := &http.Request{PostForm: url.Values{}, Form: url.Values{}, Method: http.MethodPost, URL: &url.URL{Path: "/"}}
	r.s.withNewVault(&heldAnswer{header: http.Header{}}, req, func(http.ResponseWriter) { saved = true })
	if !saved {
		t.Error("a save without a vault passphrase is held up")
	}
}

// A run that ends before the result was read keeps what to tell at the terminal, and nothing of the passphrase.
func TestAnUnreadStartOverIsKeptForTheTerminal(t *testing.T) {
	r := newLostVaultRun(t)
	copied := r.plainCopy()
	r.post(startOverPassphrasePath, r.agree())
	if _, _, ok := r.s.StartedOverUnread(); ok {
		t.Error("the running run counts the result as unread")
	}
	r.s.startOver.told.done.Folders = append(r.s.startOver.told.done.Folders, "a\x1b[31m\u202e")
	r.s.startOver.told.done.PlainCopies = append(r.s.startOver.told.done.PlainCopies, filepath.Join(r.dir, "gone.bak"))
	r.s.close()
	folders, copies, ok := r.s.StartedOverUnread()
	if !ok || len(folders) != 2 || folders[0] != vault.New(r.dir).EarlierVaults()[0] || len(copies) != 1 || copies[0] != copied {
		t.Errorf("StartedOverUnread() = %v, %v, %v", folders, copies, ok)
	}
	if strings.ContainsAny(strings.Join(folders, ""), "\x1b\u202e") || r.s.startOver.told.passphrase != "" {
		t.Error("a control character or the passphrase is left")
	}
	other := newLostVaultRun(t)
	other.s.close()
	if _, _, ok := other.s.StartedOverUnread(); ok {
		t.Error("a run that never started over tells of it")
	}
}
