package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/tui"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/web"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const windowConfig = `version: 4
services:
  echo: {provider: echo, base_url: https://echo.example.invalid}
credentials:
  kept: {type: vault}
connections:
  kept: {service: echo, credential: kept}
defaults: {}
`

const windowPhrase = "s3cret-phrase"

// windowFixture is a window whose vault is locked, beside a vault process that holds it unlocked.
type windowFixture struct {
	path     string
	registry *capability.Registry
	store    *config.Store
	opts     *Options
	server   *vaultproc.Server
	// answer is what the tester does with the secret it read; nil succeeds.
	answer func(ctx context.Context, value string) (provider.Class, error)
	// running are the temporary tools the last tester or target read was given.
	running []string
	// tested counts the testers and target reads that got their secret, asked the secrets clients asked the
	// vault process for, and requests all operations clients sent it, tool calls and tests aside.
	tested, asked, requests atomic.Int32
}

// newWindowFixture starts the vault process with the key a person unlocked, or with byMachineKey with the one
// of a vault kept unlocked.
func newWindowFixture(t *testing.T, byMachineKey bool) *windowFixture {
	t.Helper()
	withCallsInVault(t)
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	home := t.TempDir() // the machine key lies below it
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	f := &windowFixture{registry: capability.NewRegistry()}
	f.register(t)
	f.path = writeConfig(t, windowConfig)
	vaultFixtures.Store(f.path, vaultFixture{registry: f.registry})
	t.Cleanup(func() { vaultFixtures.Delete(f.path) })
	v := seedEncryptedVault(t, filepath.Dir(f.path), "kept", "token", canaryVault, windowPhrase)
	approveFixture(t, v, f.registry, f.path)
	if byMachineKey {
		v = openedByMachineKey(t, v, filepath.Dir(f.path))
	}
	f.serve(t, v)
	f.store = config.NewStore(f.path, f.registry)
	f.opts = &Options{Config: f.path, Redactor: &redact.Redactor{}}
	return f
}

// register adds the provider echo, whose tester and target browser read the secret of their connection.
func (f *windowFixture) register(t *testing.T) {
	t.Helper()
	metadata := echoProvider
	metadata.Target = config.TargetMetadata{Kinds: []config.TargetKind{{Name: "book", Forms: []string{"books/ID"}}}}
	read := func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver) (string, error) {
		value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
		if err != nil {
			return "", err
		}
		f.running = resolved.RunningTools
		f.tested.Add(1)
		return value.Secret, nil
	}
	err := f.registry.RegisterProvider(metadata, func(ctx context.Context, resolved *config.Resolved,
		secrets *secret.Resolver, _ *redact.Redactor) (provider.Class, error) {
		value, err := read(ctx, resolved, secrets)
		if err != nil {
			return "", err
		}
		if f.answer == nil {
			return provider.ClassOK, nil
		}
		return f.answer(ctx, value)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = f.registry.RegisterTargetBrowser("echo", capability.TargetBrowser{
		List: func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
			_ config.TargetListRequest) (config.TargetPage, error) {
			if _, err := read(secrets.ForConnection(ctx, resolved), resolved, secrets); err != nil {
				return config.TargetPage{}, err
			}
			return config.TargetPage{Entries: []config.TargetEntry{{Target: "books/1", Name: "One", Kind: "book"}}}, nil
		},
		ResolveURL: func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor, string,
			string) ([]config.TargetEntry, error) {
			return nil, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// openedByMachineKey keeps v unlocked and returns the vault below dir as a vault process opens it.
func openedByMachineKey(t *testing.T, v *vault.Vault, dir string) *vault.Vault {
	t.Helper()
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.New(dir).UnlockForVaultProcess(windowPhrase); err != nil {
		t.Fatal(err)
	}
	opened := vault.New(dir)
	if ok, err := opened.UnlockWithMachineKey(); !ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v", ok, err)
	}
	return opened
}

// serve starts the vault process that holds v and counts what clients ask it.
func (f *windowFixture) serve(t *testing.T, v *vault.Vault) {
	t.Helper()
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	f.server, err = vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{KeepLog: true, RetentionDays: 90,
		Execute: executeInvokes(loadVaultFixture, nil), OnRequest: func(string) {
			f.requests.Add(1)
		}, OnSent: wantNoSecretSent(t, snap)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.server.Close() })
}

// tester is the connection test of the editor.
func (f *windowFixture) tester() tui.Tester {
	return manage.New(f.store, nil, connlog.SurfaceTUI, f.opts.Redactor).
		WithConnectionCheck(connectionCheck(f.opts, f.registry)).TestConnection
}

// editor is the TUI of 'qconnect tui' on the Connections list, with a function that presses a key and returns
// the command it caused.
func (f *windowFixture) editor(t *testing.T) (*tui.Model, func(string) tea.Cmd) {
	t.Helper()
	secrets, err := tuiSecrets(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	svc := manage.New(f.store, secrets, connlog.SurfaceTUI, f.opts.Redactor).
		WithConnectionCheck(connectionCheck(f.opts, f.registry))
	m, err := tui.New(svc, f.store, svc.TestConnection, secrets, f.opts.Redactor)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	press := func(key string) tea.Cmd {
		m.View()
		msg := tea.KeyPressMsg{Code: []rune(key)[0], Text: key}
		if key == "down" {
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		}
		_, cmd := m.Update(msg)
		return cmd
	}
	press("3") // the Connections area
	press("down")
	return m, press
}

// drawn is what the editor shows, without its styling and line breaks.
func drawn(m *tui.Model) string {
	return strings.Join(strings.Fields(ansi.Strip(m.View().Content)), " ")
}

// receive is the next value of c, which what names.
func receive[T any](t *testing.T, what string, c <-chan T) (v T) {
	t.Helper()
	select {
	case v = <-c:
	case <-time.After(30 * time.Second):
		t.Fatalf("waited too long for %s", what)
	}
	return v
}

// hold makes the tester wait for the end of its call, and returns when it started and why it ended.
func (f *windowFixture) hold() (started <-chan struct{}, ended <-chan error) {
	s, e := make(chan struct{}), make(chan error, 1)
	f.answer = func(ctx context.Context, _ string) (provider.Class, error) {
		close(s)
		<-ctx.Done()
		e <- ctx.Err()
		return "", ctx.Err()
	}
	return s, e
}

func TestTheTUITestsAConnectionInTheVaultProcess(t *testing.T) {
	f := newWindowFixture(t, false)
	m, press := f.editor(t)
	cmd := press("t")
	if cmd == nil {
		t.Fatalf("t started no test: %s", drawn(m))
	}
	before := vaultCalls.Load()
	m.Update(cmd())
	if view := drawn(m); f.tested.Load() != 1 || vaultCalls.Load() != before+1 ||
		!strings.Contains(view, "Echo accepted the connection") {
		t.Errorf("tested %d times, view: %s", f.tested.Load(), view)
	}
	// The window logs the test, the process that ran it does not log it again.
	if _, lines := logEntries(t, filepath.Dir(f.opts.Config)); len(lines) != 1 ||
		!strings.Contains(string(lines[0]), `"path":"tui","operation":"config.connection.test"`) {
		t.Errorf("log = %s, want one entry for the test", lines)
	}
}

func TestTheWebPageTestsAConnectionInTheVaultProcess(t *testing.T) {
	f := newWindowFixture(t, false)
	secrets, err := webSecrets(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	svc := manage.New(f.store, secrets, connlog.SurfaceWeb, f.opts.Redactor).
		WithConnectionCheck(connectionCheck(f.opts, f.registry))
	server, err := web.New(func(*config.Config) web.Overview { return web.Overview{} }, secrets.Vault(), svc, secrets,
		f.opts.Redactor, svc.TestConnection)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- server.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-served })
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	read := func(resp *http.Response, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d, %v: %s", resp.StatusCode, err, body)
		}
		return body
	}
	read(client.Get(server.URL()))
	root, _, _ := strings.Cut(server.URL(), "?")
	page := root + "connections/kept"
	form := url.Values{"csrf": {csrfMatch(t, read(client.Get(page)))}}
	req, err := http.NewRequest(http.MethodPost, page+"/test", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://"+server.Addr())
	before := vaultCalls.Load()
	if body := read(client.Do(req)); f.tested.Load() != 1 || vaultCalls.Load() != before+1 ||
		!strings.Contains(string(body), "Test succeeded") {
		t.Errorf("tested %d times, page: %s", f.tested.Load(), body)
	}
}

// A lock cuts a running test off: the tester ends, the editor says that the vault is locked, the process ends.
func TestALockEndsARunningConnectionTest(t *testing.T) {
	f := newWindowFixture(t, false)
	started, ended := f.hold()
	m, press := f.editor(t)
	cmd := press("t")
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	receive(t, "the test in the process", started)
	client, err := vaultproc.ProcessClientOf(vault.New(filepath.Dir(f.path)))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	receive(t, "the end of the tester", ended)
	m.Update(receive(t, "the result of the test", done))
	if view := drawn(m); !strings.Contains(view, "vault holding the secret of kept.token is locked") {
		t.Errorf("view: %s", view)
	}
	receive(t, "the end of the process", f.server.Done())
}

// A window that gives a test up ends it in the process.
func TestAWindowEndsItsConnectionTest(t *testing.T) {
	f := newWindowFixture(t, false)
	started, ended := f.hold()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	test := f.tester()
	go func() { _, _, err := test(ctx, "kept"); result <- err }()
	receive(t, "the test in the process", started)
	cancel()
	receive(t, "the end of the tester", ended)
	if err := receive(t, "the answer to the window", result); !errors.Is(err, context.Canceled) {
		t.Errorf("test = %v", err)
	}
}

func TestTheConnectionTestCarriesItsFailureAndNeedsApproval(t *testing.T) {
	f := newWindowFixture(t, false)
	test := f.tester()
	var seen string
	f.answer = func(_ context.Context, value string) (provider.Class, error) {
		seen = value
		return provider.ClassAuth, &provider.TestFailure{Class: provider.ClassAuth, Text: "the key is refused"}
	}
	class, _, err := test(context.Background(), "kept")
	var failed *provider.TestFailure
	if class != provider.ClassAuth || !errors.As(err, &failed) || failed.Class != provider.ClassAuth ||
		failed.Text != "the key is refused" || seen != canaryVault {
		t.Errorf("failed test = %q, %#v", class, err)
	}

	cfg, err := f.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Services["echo"] = config.Service{Provider: "echo", BaseURL: "https://other.example.invalid"}
	if err := f.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	f.tested.Store(0)
	var approval *secret.ApprovalRequiredError
	if _, _, err := test(context.Background(), "kept"); !errors.As(err, &approval) || f.tested.Load() != 0 {
		t.Errorf("test of a changed connection = %v, provider asked %d times", err, f.tested.Load())
	}
}

// The test in the vault process knows the temporary tools that run, as the one in the window does.
func TestTheVaultProcessTestsWithTheRunningTools(t *testing.T) {
	f := newWindowFixture(t, false)
	schema := json.RawMessage(`{"type":"object"}`)
	for _, id := range []string{"echo.pages.get", "echo.pages.list"} {
		descriptor := capability.Descriptor{ID: id, Version: 1, Description: "Echo", Provider: "echo",
			Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"}, InputSchema: schema, OutputSchema: schema}
		if err := f.registry.Register("echo", capability.Operation{Descriptor: descriptor,
			Handler: (&echoFixture{}).echo}); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := f.store.Load()
	if err != nil {
		t.Fatal(err)
	}
	conn := cfg.Connections["kept"]
	conn.Tools = []string{}
	conn.TemporaryTools = []config.TemporaryTool{{Tool: "echo.pages.get", Until: "2000-01-01"},
		{Tool: "echo.pages.list", Until: config.FormatActiveUntil(time.Now().Add(time.Hour))}}
	cfg.Connections["kept"] = conn
	if err := f.store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	v := vault.New(filepath.Dir(f.path))
	if _, err := v.Unlock(windowPhrase); err != nil {
		t.Fatal(err)
	}
	approveFixture(t, v, f.registry, f.path)
	before := vaultCalls.Load()
	class, _, err := f.tester()(context.Background(), "kept")
	if class != provider.ClassOK || err != nil || vaultCalls.Load() == before ||
		!slices.Equal(f.running, []string{"echo.pages.list"}) {
		t.Errorf("test = %q, %v with the running tools %v, want the one that runs, in the process", class, err, f.running)
	}
}

// A window unlocked itself tests with its own secrets; the vault process runs nothing for it.
func TestAnUnlockedWindowTestsItself(t *testing.T) {
	f := newWindowFixture(t, false)
	secrets, err := tuiSecrets(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secrets.Vault().Unlock(windowPhrase); err != nil {
		t.Fatal(err)
	}
	before := vaultCalls.Load()
	class, _, err := f.tester()(context.Background(), "kept")
	if class != provider.ClassOK || err != nil || f.tested.Load() != 1 || vaultCalls.Load() != before {
		t.Errorf("test = %q, %v, tested %d times, %d calls in the process", class, err, f.tested.Load(),
			vaultCalls.Load()-before)
	}
}

// chooser is the target choice of a window, with the resolver it reads with.
func (f *windowFixture) chooser(t *testing.T) (*secret.Resolver, func(manage.AdminProof) (config.TargetPage, error)) {
	t.Helper()
	secrets, err := tuiSecrets(f.opts)
	if err != nil {
		t.Fatal(err)
	}
	svc := manage.New(f.store, secrets, connlog.SurfaceTUI, f.opts.Redactor).
		WithTargetSource(targetSource(f.opts, f.registry))
	return secrets, func(proof manage.AdminProof) (config.TargetPage, error) {
		page, _, err := svc.ListTargets(context.Background(), proof, "kept", config.TargetListRequest{Kind: "book"})
		return page, err
	}
}

// Choosing targets needs the admin proof, which unlocks the window, so a locked window reads nothing and an
// unlocked one reads with its own secrets, whether a person or the machine key unlocked the vault process.
func TestTargetChoiceNeverReadsASecretOfALockedWindow(t *testing.T) {
	for name, byMachineKey := range map[string]bool{"unlocked by a person": false, "by the machine key": true} {
		t.Run(name, func(t *testing.T) {
			f := newWindowFixture(t, byMachineKey)
			secrets, list := f.chooser(t)
			v := secrets.Vault()
			proof, locked, err := manage.BeginAdmin(v)
			if err != nil || !locked || proof.Granted() {
				t.Fatalf("BeginAdmin() = %v, %v, %v", proof.Granted(), locked, err)
			}
			before := vaultCalls.Load()
			var refused *manage.TargetChoiceError
			if _, err := list(proof); !errors.As(err, &refused) || refused.Code != "admin-required" {
				t.Errorf("locked window = %v", err)
			}
			if f.tested.Load() != 0 || f.requests.Load() != 0 || vaultCalls.Load() != before {
				t.Errorf("a refused choice asked the provider %d and the process %d times", f.tested.Load(),
					f.requests.Load())
			}

			if proof, err = manage.VerifyAdmin(v, windowPhrase); err != nil {
				t.Fatal(err)
			}
			page, err := list(proof)
			if err != nil || len(page.Entries) != 1 || f.tested.Load() != 1 || vaultCalls.Load() != before {
				t.Errorf("unlocked window = %+v, %v", page, err)
			}
		})
	}
}

// A vault without a passphrase asks for no proof and hands out nothing, also beside a process that still holds
// the vault it was before.
func TestTargetChoiceWithoutAPassphraseAsksNoProcess(t *testing.T) {
	f := newWindowFixture(t, false)
	dir := vault.New(filepath.Dir(f.path)).Dir()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	vaulttest.Unencrypted(t, filepath.Dir(dir), vaulttest.Secret{Credential: "kept", Role: "token", Value: canaryVault})
	secrets, list := f.chooser(t)
	proof, locked, err := manage.BeginAdmin(secrets.Vault())
	if err != nil || locked || !proof.Granted() {
		t.Fatalf("BeginAdmin() = %v, %v, %v", proof.Granted(), locked, err)
	}
	var refused *manage.TargetChoiceError
	if _, err := list(proof); !errors.As(err, &refused) || refused.Code != "vault-locked" ||
		err.Error() != vault.ErrNoPassphrase.Error() {
		t.Errorf("choice = %v", err)
	}
	if f.tested.Load() != 0 {
		t.Errorf("the provider read %d secrets", f.tested.Load())
	}
}
