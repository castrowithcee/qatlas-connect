package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/web"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func plainCopyBeside(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte("synthetic"), 0o600)); err != nil {
		t.Fatal(err)
	}
	return path
}

var agreedPattern = regexp.MustCompile(`name="agreed" value="([^"]+)"`)

// startOverInBrowser couples a browser with server and starts over with nextPhrase, without reading the result.
func startOverInBrowser(t *testing.T, server *web.Server) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	page := func(resp *http.Response, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return body
	}
	link := server.URL()
	base, _, _ := strings.Cut(link, "?")
	page(client.Get(link))
	form := url.Values{"csrf": {csrfMatch(t, page(client.Get(base+"vault/start-over")))}, "agree": {"1"},
		"passphrase": {nextPhrase}, "passphrase_confirm": {nextPhrase}}
	post := func(target string) []byte {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", "http://"+server.Addr())
		return page(client.Do(req))
	}
	agreed := agreedPattern.FindSubmatch(post(base + "vault/start-over"))
	if agreed == nil {
		t.Fatal("the question leads to no passphrase form")
	}
	form.Set("agreed", string(agreed[1]))
	if body := post(base + "vault/start-over/passphrase"); !strings.Contains(string(body), "The vault is empty now") {
		t.Fatalf("the browser shows no result:\n%s", body)
	}
}

// A web run that ends before the person confirmed the result of a start over tells it at the terminal: the folder, the
// unencrypted copies that are still there, and the way to a recovery key.
func TestTheEndedWebRunTellsAnUnreadStartOver(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase)
	copied := plainCopyBeside(t, dir)
	red, v := &redact.Redactor{}, vault.New(dir)
	secrets := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, red).WithVault(v, nil)
	svc := manage.New(config.NewStore(configIn(dir), sharedRegistry()), secrets, connlog.SurfaceWeb, red).WithVaultProcessSupport(false)
	server, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, v, svc, secrets, red, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stderr, ended := &syncBuffer{}, make(chan error, 1)
	go func() { ended <- runWebServer(ctx, server, stderr) }()
	startOverInBrowser(t, server)
	cancel()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	folders := vault.New(dir).EarlierVaults()
	if len(folders) != 1 {
		t.Fatalf("folders %v, want one", folders)
	}
	for _, want := range []string{folders[0], copied, "'qconnect vault recovery-key create'"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	}
	if strings.Contains(stderr.String(), nextPhrase) {
		t.Error("the terminal shows the passphrase")
	}
	if _, err := os.Stat(copied); err != nil {
		t.Errorf("the copy went unread: %v", err)
	}
}
