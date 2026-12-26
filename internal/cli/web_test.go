package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/web"
	"github.com/castrowithcee/qatlas-kit/redact"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

const webSyntheticSecret = "WEB_TEST_SYNTHETIC_SECRET_TOKEN"

const webTestConfig = `
version: 4
services:
  wiki:
    provider: bookstack
    base_url: https://wiki.example.invalid
credentials:
  reader:
    type: env
    values:
      token-id: WEB_TEST_SYNTHETIC_SECRET_TOKEN
      token-secret: WEB_TEST_SYNTHETIC_SECRET_KEY
connections:
  wiki:
    service: wiki
    credential: reader
    description: read-only account on the team wiki
defaults:
  connections: {}
`

// syncBuffer is an io.Writer a background goroutine writes to while the test thread polls it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestWebCommandNoArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	opts := &Options{Redactor: &redact.Redactor{}}
	code := run(newRootCommand(opts, sharedRegistry()), opts, []string{"web", "extra"}, &stdout, &stderr)
	if code != exitUsage {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitUsage, stderr.String())
	}
}

// TestWebCommandStartsCouplesAndStopsOnSignal exercises the command as a person would run it: it prints
// the local coupling URL, calls the injected opener with a file that leads to it, never leaks the
// synthetic secret the fixture configuration names, and a SIGINT (the same signal ctrl+c sends) stops it cleanly.
func TestWebCommandStartsCouplesAndStopsOnSignal(t *testing.T) {
	path := writeWebConfig(t)
	setLaunchHome(t)

	open, opened := fakeOpener(t)
	opts := &Options{Redactor: &redact.Redactor{}, Opener: open}

	var stdout bytes.Buffer
	stderr := &syncBuffer{}
	codeCh := make(chan int, 1)
	go func() {
		codeCh <- run(newRootCommand(opts, sharedRegistry()), opts, []string{"web", "--config", path}, &stdout,
			stderr)
	}()

	couplingURL := waitForURL(t, stderr)
	launchFile := opened()
	assertLaunchFile(t, launchFile, couplingURL)

	if runtime.GOOS == "windows" {
		// os.Process.Signal(syscall.SIGINT) is not supported on Windows, so the signal-triggered stop
		// this test otherwise exercises cannot be sent here; the context-cancel stop path it shares
		// with a real SIGINT is covered platform-neutrally in internal/web/server_test.go.
		t.Skip("sending SIGINT to the current process is not supported on windows")
	}

	process, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatalf("find own process: %v", err)
	}
	if err := process.Signal(syscall.SIGINT); err != nil {
		t.Fatalf("send SIGINT: %v", err)
	}

	select {
	case code := <-codeCh:
		if code != exitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("'qconnect web' did not stop after SIGINT")
	}

	if stdout.Len() != 0 {
		t.Fatalf("stdout must stay empty, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), webSyntheticSecret) || strings.Contains(stderr.String(), webSyntheticSecret) {
		t.Fatalf("synthetic secret leaked to process output: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(launchFile); !os.IsNotExist(err) {
		t.Fatalf("launch file after the command ended: %v, want it gone", err)
	}
}

// TestWebCommandRemovesTheLaunchFileOnceCoupled confirms that the file does not outlive its one use.
func TestWebCommandRemovesTheLaunchFileOnceCoupled(t *testing.T) {
	setLaunchHome(t)
	open, opened := fakeOpener(t)
	srv, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Run(ctx) }()
	remove, err := launchBrowser(ctx, srv, open)
	if err != nil {
		t.Fatalf("launchBrowser: %v", err)
	}
	t.Cleanup(remove)
	path := opened()
	assertLaunchFile(t, path, srv.URL())

	resp, err := http.Get(srv.URL())
	if err != nil {
		t.Fatalf("couple: %v", err)
	}
	resp.Body.Close()
	deadline := time.Now().Add(webOutputTimeout)
	for {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("launch file still exists after the browser was coupled")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestLaunchBrowserRemovesTheFileWhenOpeningFails confirms that a machine without a browser keeps nothing.
func TestLaunchBrowserRemovesTheFileWhenOpeningFails(t *testing.T) {
	setLaunchHome(t)
	srv, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = srv.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	var path string
	_, err = launchBrowser(ctx, srv, func(p string) error { path = p; return os.ErrNotExist })
	if err == nil || path == "" {
		t.Fatalf("launchBrowser = %v with file %q, want the opener's error", err, path)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("launch file after a failed start: %v, want it gone", err)
	}
}

// setLaunchHome keeps launch files out of the real home and temporary directories.
func setLaunchHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"HOME", "TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

// assertLaunchFile checks that the opener's argument names a private file that leads to url, and that the
// argument itself carries nothing of the token.
func assertLaunchFile(t *testing.T, path, url string) {
	t.Helper()
	_, token, _ := strings.Cut(url, "token=")
	if token == "" || strings.Contains(path, token) || strings.Contains(path, "token=") {
		t.Fatalf("opener argument %q must not carry the token of %q", path, url)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("launch file: %v", err)
	}
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Fatalf("launch file mode = %o, want 600", perm)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read launch file: %v", err)
	}
	if !strings.Contains(string(content), `content="0;url=`+url+`"`) {
		t.Fatalf("launch file does not lead to %q: %s", url, content)
	}
}

// TestOverviewMasksTheAccessValuesOfAServiceBaseURL confirms that a service base_url carrying userinfo or
// secret query values reaches the browser overview with those values replaced.
func TestOverviewMasksTheAccessValuesOfAServiceBaseURL(t *testing.T) {
	const host = "wiki.example.invalid"
	cfg := &config.Config{Services: map[string]config.Service{
		"wiki": {Provider: "bookstack", BaseURL: "https://synthetic-user:synthetic-pass@" + host + "/path?token=synthetic-token&page=1"},
		"user": {Provider: "bookstack", BaseURL: "https://synthetic-user@" + host + "/path"},
	}}
	overview := buildOverview(capability.NewRegistry(), cfg)
	got := map[string]string{}
	for _, row := range overview.Services {
		got[row.Name] = row.BaseURL
	}
	want := map[string]string{
		"wiki": "https://***:***@wiki.example.invalid/path?token=***&page=1",
		"user": "https://***@wiki.example.invalid/path",
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("overview base URL of %s = %q, want %q", name, got[name], w)
		}
	}
}

const webAdminSyntheticPassphrase = "web-admin-synthetic-passphrase-0123"

var csrfPattern = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

// TestWebCommandAdminApprovalBrowserAndTerminal exercises 'qconnect web' end to end against a real encrypted
// synthetic vault: the coupled browser's own overview shows admin approval as not active, the masked
// browser form grants it with the right passphrase, and this process's own terminal, reading a line and
// then the passphrase through the same hidden path every other management command uses, grants it again
// after it lapses.
func TestWebCommandAdminApprovalBrowserAndTerminal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(vaultCredentialConfig), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if err := vault.New(dir).Encrypt(webAdminSyntheticPassphrase); err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	red := &redact.Redactor{}
	stdinR, stdinW := io.Pipe()
	t.Cleanup(func() { stdinW.Close() })
	setLaunchHome(t)
	open, opened := fakeOpener(t)
	opts := &Options{
		Redactor: red,
		Input:    stdinR,
		Opener:   open,
		Secrets: secret.NewWith(os.Getenv, secret.NewMemoryStore(),
			secret.NewFile(filepath.Join(dir, secret.FileName)), red).WithVault(vault.New(dir), kitvault.ReadPassphrase),
	}

	var stdout bytes.Buffer
	stderr := &syncBuffer{}
	codeCh := make(chan int, 1)
	go func() {
		codeCh <- run(newRootCommand(opts, sharedRegistry()), opts, []string{"web", "--config", configIn(dir)},
			&stdout, stderr)
	}()
	stopWebOnCleanup(t, codeCh)

	couplingURL := waitForURL(t, stderr)
	assertLaunchFile(t, opened(), couplingURL)

	waitForOutput(t, stderr, "press enter here to approve the coupled browser")

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := &http.Client{Jar: jar}

	resp, err := client.Get(couplingURL)
	if err != nil {
		t.Fatalf("couple: %v", err)
	}
	resp.Body.Close()
	resp, err = client.Get(couplingURL[:strings.Index(couplingURL, "?")])
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "Admin approval not active") {
		t.Fatalf("overview after coupling = %q, want admin not active", body)
	}
	csrf := csrfMatch(t, body)
	overview := couplingURL[:strings.Index(couplingURL, "?")]
	origin, adminURL := overview[:strings.LastIndex(strings.TrimSuffix(overview, "/"), "/")], overview+"admin"
	// Wrong passphrase over the browser form: generic failure, still not active.
	wrongResp, err := postAdminForm(t, client, adminURL, origin, csrf, "not-the-synthetic-passphrase")
	if err != nil {
		t.Fatalf("wrong passphrase post: %v", err)
	}
	wrongBody, _ := io.ReadAll(wrongResp.Body)
	wrongResp.Body.Close()
	if !strings.Contains(string(wrongBody), "wrong passphrase") {
		t.Fatalf("wrong passphrase body = %q, want the generic failure line", wrongBody)
	}

	// Right passphrase over the browser form grants it.
	rightResp, err := postAdminForm(t, client, adminURL, origin, csrf, webAdminSyntheticPassphrase)
	if err != nil {
		t.Fatalf("right passphrase post: %v", err)
	}
	rightBody, _ := io.ReadAll(rightResp.Body)
	rightResp.Body.Close()
	if !strings.Contains(string(rightBody), "Admin approval active") {
		t.Fatalf("overview after right passphrase = %q, want admin active", rightBody)
	}
	if strings.Contains(string(rightBody), webAdminSyntheticPassphrase) {
		t.Fatalf("overview leaked the passphrase: %s", rightBody)
	}

	// The terminal path: readVaultPassphrase is the same seam every management command already uses.
	withVaultPassphrase(t, sequencedPassphrases(webAdminSyntheticPassphrase))
	if _, err := stdinW.Write([]byte("\n")); err != nil {
		t.Fatalf("write to stdin pipe: %v", err)
	}

	waitForOutput(t, stderr, "admin approval granted")
	if stdout.Len() != 0 {
		t.Fatalf("stdout must stay empty, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), webAdminSyntheticPassphrase) || strings.Contains(stderr.String(), webAdminSyntheticPassphrase) {
		t.Fatalf("synthetic passphrase leaked to process output: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

// TestRunTerminalAdminWithoutCoupledSession confirms that pressing enter before any browser has coupled
// reports that plainly, without ever prompting for a passphrase: readVaultPassphrase here would panic if
// called at all.
func TestRunTerminalAdminWithoutCoupledSession(t *testing.T) {
	withVaultPassphrase(t, func(string) (string, error) {
		t.Fatal("readVaultPassphrase must not be called without a coupled session")
		return "", nil
	})

	srv, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Run(ctx) }()

	stdinR, stdinW := io.Pipe()
	t.Cleanup(func() { stdinW.Close() })
	stderr := &syncBuffer{}
	go runTerminalAdmin(ctx, stdinR, stderr, srv, nil)

	if _, err := stdinW.Write([]byte("\n")); err != nil {
		t.Fatalf("write to stdin pipe: %v", err)
	}

	waitForOutput(t, stderr, "no browser is coupled yet")
}

// TestRunTerminalAdminWrongPassphrase confirms a wrong passphrase on the terminal path is reported as
// exactly that, distinct from the generic refusal every other failure still gets, and with the way out where the
// vault has a recovery key.
func TestRunTerminalAdminWrongPassphrase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(vaultCredentialConfig), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	v := vault.New(dir)
	if err := v.Encrypt(webAdminSyntheticPassphrase); err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := v.NewRecoveryKey(webAdminSyntheticPassphrase); err != nil {
		t.Fatalf("NewRecoveryKey: %v", err)
	}

	srv, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, vault.New(dir), nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Run(ctx) }()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := &http.Client{Jar: jar}
	resp, err := client.Get(srv.URL())
	if err != nil {
		t.Fatalf("couple: %v", err)
	}
	resp.Body.Close()

	withVaultPassphrase(t, sequencedPassphrases("not-the-synthetic-passphrase"))

	stdinR, stdinW := io.Pipe()
	t.Cleanup(func() { stdinW.Close() })
	stderr := &syncBuffer{}
	go runTerminalAdmin(ctx, stdinR, stderr, srv, v)

	if _, err := stdinW.Write([]byte("\n")); err != nil {
		t.Fatalf("write to stdin pipe: %v", err)
	}

	waitForOutput(t, stderr, "wrong passphrase; if you forgot it, 'qconnect vault passphrase --recovery-key'")
}

// postAdminForm posts the admin passphrase form the way a real browser would: with the Origin header a
// browser always sends for a cross-document form submission, which net/http's own client never adds on its
// own.
func postAdminForm(t *testing.T, client *http.Client, adminURL, origin, csrf, passphrase string) (*http.Response, error) {
	t.Helper()
	form := url.Values{"csrf": {csrf}, "passphrase": {passphrase}}.Encode()
	req, err := http.NewRequest(http.MethodPost, adminURL, strings.NewReader(form))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	return client.Do(req)
}

// webOutputTimeout bounds waits for output that depends on scrypt or on slow CI scheduling.
const webOutputTimeout = 30 * time.Second

// waitForOutput polls buf until it contains want and fails with the output so far on timeout.
func waitForOutput(t *testing.T, buf *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(webOutputTimeout)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("output never contained %q, output: %s", want, buf.String())
}

// fakeOpener stands in for the system browser so no test run opens a real window. wait returns the
// argument the command handed to it.
func fakeOpener(t *testing.T) (open func(string) error, wait func() string) {
	opened := make(chan string, 1)
	open = func(path string) error {
		select {
		case opened <- path:
		default:
		}
		return nil
	}
	wait = func() string {
		t.Helper()
		select {
		case path := <-opened:
			return path
		case <-time.After(webOutputTimeout):
			t.Fatal("'qconnect web' never called its opener")
			return ""
		}
	}
	return open, wait
}

// stopWebOnCleanup stops a running 'qconnect web' with the SIGINT it listens for and waits briefly for it.
func stopWebOnCleanup(t *testing.T, codeCh <-chan int) {
	t.Cleanup(func() {
		process, err := os.FindProcess(os.Getpid())
		if err == nil && runtime.GOOS != "windows" {
			_ = process.Signal(syscall.SIGINT)
		}
		select {
		case <-codeCh:
		case <-time.After(5 * time.Second):
		}
	})
}

func waitForURL(t *testing.T, buf *syncBuffer) string {
	t.Helper()
	deadline := time.Now().Add(webOutputTimeout)
	for time.Now().Before(deadline) {
		if idx := strings.Index(buf.String(), "http://127.0.0.1:"); idx >= 0 {
			rest := buf.String()[idx:]
			end := strings.IndexAny(rest, " \n)")
			if end < 0 {
				end = len(rest)
			}
			return rest[:end]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("'qconnect web' never printed a local coupling URL")
	return ""
}

func csrfMatch(t *testing.T, body []byte) string {
	t.Helper()
	m := csrfPattern.FindSubmatch(body)
	if m == nil {
		t.Fatalf("no csrf hidden field found in body: %s", body)
	}
	return string(m[1])
}

// writeWebConfig writes a minimal, valid configuration whose only secret-shaped value is a synthetic
// environment variable *name*, never a secret value, and returns its path.
func writeWebConfig(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/config.yaml"
	if err := os.WriteFile(path, []byte(webTestConfig), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}
