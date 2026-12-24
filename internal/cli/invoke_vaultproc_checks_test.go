package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// send hands the vault process a call without any check of the caller, as another program of the user could.
func (f *echoFixture) send(t *testing.T, path, operation, connection string) application.Outcome {
	t.Helper()
	return f.sendWith(t, path, application.InvokeRequest{Operation: operation, Connection: connection,
		Arguments: json.RawMessage(`{}`)}, secret.CallerValues{})
}

// sendWith is send for any request, with values the caller claims to have.
func (f *echoFixture) sendWith(t *testing.T, path string, request application.InvokeRequest,
	values secret.CallerValues) application.Outcome {
	t.Helper()
	data, err := f.sendCall(map[string]any{"config_path": path, "request": request, "values": values})
	if err != nil {
		t.Fatalf("Invoke() = %v", err)
	}
	for _, value := range []string{canaryVault, canaryShared, callerCanary} {
		if strings.Contains(string(data), value) {
			t.Errorf("the outcome holds a secret: %s", data)
		}
	}
	return application.DecodeOutcome(data)
}

func (f *echoFixture) sendCall(call map[string]any) ([]byte, error) {
	request, err := json.Marshal(call)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	answer, err := f.client.Invoke(ctx, vaultproc.Invocation{Request: request, Waits: call["wait"] != nil})
	if err != nil {
		return nil, err
	}
	return answer.Outcome, answer.Logged(nil)
}

// What the vault process checks counts, whatever the caller checked: each of these calls ends before the provider,
// and none of them brings out the secret.
func TestVaultProcessChecksACallItself(t *testing.T) {
	f := newEchoFixture(t)
	if got := f.send(t, f.path, "echo.pages.get", "kept"); got.Err != nil ||
		string(got.Response.Result) != `{"note":"sent [redacted]"}` || f.requests.Load() != 1 {
		t.Fatalf("an approved call = %+v after %d requests, want its redacted result", got, f.requests.Load())
	}
	foreign := writeConfig(t, echoConfig)
	refused := func(name string, got application.Outcome, code, text string) {
		t.Helper()
		if got.Err == nil || string(codeFor(got.Err)) != code || !strings.Contains(got.Err.Error(), text) ||
			f.requests.Load() != 1 {
			t.Errorf("%s: %v after %d requests, want %s with %q before the provider", name, got.Err,
				f.requests.Load(), code, text)
		}
	}
	refused("a foreign configuration", f.send(t, foreign, "echo.pages.get", "kept"), "runtime", "does not belong to the vault")
	refused("a relative configuration", f.send(t, "config.yaml", "echo.pages.get", "kept"), "runtime", "does not belong to the vault")
	refused("a tool not released", f.send(t, f.path, "echo.pages.get", "narrow"), "unsupported-capability", "echo.pages.get")
	refused("a keyring credential", f.send(t, f.path, "echo.pages.get", "ring"), "runtime", "runs only calls")
	refused("a request for tools", f.send(t, f.path, application.OperationRequest, ""), "invalid-request", "could not read")

	data, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(data), "https://echo.example.invalid", "https://moved.example.invalid", 1)
	if err := os.WriteFile(f.path, []byte(moved), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("a changed address", f.send(t, f.path, "echo.pages.get", "kept"), "approval-required", "not approved")
	approveFixture(t, f.vault, f.registry, f.path)
	if got := f.send(t, f.path, "echo.pages.get", "kept"); got.Err != nil {
		t.Fatalf("after the approval of the change = %v", got.Err)
	}
	f.requests.Store(1)
	if n, err := f.vault.Revoke([]string{"kept"}); err != nil || n != 1 {
		t.Fatalf("Revoke() = %d, %v", n, err)
	}
	refused("a withdrawn approval", f.send(t, f.path, "echo.pages.get", "kept"), "approval-required", "not approved")
}

// runRegistry runs one command over registry with the resolver a run builds itself.
func runRegistry(t *testing.T, registry *capability.Registry, args ...string) (int, string, string) {
	t.Helper()
	return runOptions(t, registry, &Options{Redactor: &redact.Redactor{}}, args...)
}

func runOptions(t *testing.T, registry *capability.Registry, opts *Options, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	opts.Input = strings.NewReader("")
	code := run(newRootCommand(opts, registry), opts, args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// A call or a test that names no home directory a system could have is not run.
func TestTheHomeOfACallerIsChecked(t *testing.T) {
	f := newEchoFixture(t)
	for name, home := range map[string]string{"relative": "home", "with NUL": filepath.Join(t.TempDir(), "a\x00b"),
		"too long": filepath.Join(t.TempDir(), strings.Repeat("a", 33<<10))} {
		request := map[string]any{"config_path": f.path, "home": home, "connection": "kept", "values": secret.CallerValues{},
			"proxy": struct{}{}}
		data, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		answer, err := f.client.TestConnection(context.Background(), data)
		if err != nil || !strings.Contains(string(answer), "could not read") {
			t.Errorf("%s: test = %s, %v, want it unreadable", name, answer, err)
		}
		delete(request, "connection")
		request["request"] = application.InvokeRequest{Operation: "echo.pages.get", Connection: "kept", Arguments: json.RawMessage(`{}`)}
		data, err = f.sendCall(request)
		if err != nil || !strings.Contains(string(data), "could not read") {
			t.Errorf("%s: invoke = %s, %v, want it unreadable", name, data, err)
		}
	}
	if f.requests.Load() != 0 || f.sent.Load() != nil {
		t.Error("the provider got a request")
	}
}

// Without a vault process a call that cannot ask for the passphrase ends with a locked vault.
func TestCallsWithoutAVaultProcessFindTheVaultLocked(t *testing.T) {
	f := newEchoFixture(t)
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), f.client)
	before := vaultCalls.Load()
	code, stdout, stderr := runRegistry(t, f.registry, "invoke", "echo.pages.get", "--connection", "kept", "--config", f.path)
	if code != exitRuntime || stdout != "" || !strings.Contains(stderr, "vault-locked") || f.requests.Load() != 0 || vaultCalls.Load() != before {
		t.Errorf("exit %d, %q, %q after %d requests, want vault-locked and none", code, stdout, stderr, f.requests.Load())
	}
}

// rotatingRegistry has a tool that needs an access token, which a grant issues for the refresh token
// first-refresh-token alone and rotates to second-refresh-token, and counts the grants.
func rotatingRegistry(t *testing.T) (*capability.Registry, *atomic.Int32) {
	t.Helper()
	grants := &atomic.Int32{}
	token := config.TokenMetadata{Scopes: map[string][]string{"tokens.items.get": {"items.read"}}}
	options := provider.TokenOptions{Token: token, Cache: provider.NewTokenCache(time.Now),
		Grants: map[config.TokenProcedure]provider.TokenGrant{config.TokenConsent: func(_ context.Context,
			req provider.TokenRequest) (provider.Token, error) {
			if grants.Add(1); req.Secrets.RefreshToken != "first-refresh-token" {
				return provider.Token{}, errors.New("another refresh token was redeemed")
			}
			return provider.Token{Access: issuedToken, Refresh: "second-refresh-token", Expiry: time.Now().Add(time.Hour)}, nil
		}}}
	registry := capability.NewRegistry()
	if err := registry.RegisterProvider(config.ProviderMetadata{ID: "tokens", Name: "Tokens",
		SecretRoles: config.TokenSecretRoles(), Token: &token}, nil); err != nil {
		t.Fatal(err)
	}
	descriptor := capability.Descriptor{ID: "tokens.items.get", Version: 1, Description: "Read", Provider: "tokens",
		Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
			Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
		InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}
	handler := func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
		_ json.RawMessage) (any, error) {
		source, err := provider.OpenTokenSource(ctx, resolved, secrets, red, options)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, source.Check(ctx)
	}
	if err := registry.Register("tokens", capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
		t.Fatal(err)
	}
	return registry, grants
}

// rotatingFixture is a vault process whose vault holds first-refresh-token for the tool of rotatingRegistry, with
// the count of its grants and the path of its configuration.
func rotatingFixture(t *testing.T) (*capability.Registry, *atomic.Int32, string) {
	t.Helper()
	withCallsInVault(t)
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	registry, grants := rotatingRegistry(t)
	path := vaulted(t, registry, writeConfig(t, `version: 4
services:
  items: {provider: tokens, base_url: https://items.example.invalid}
credentials:
  login: {provider: tokens, type: keyring}
connections:
  work: {service: items, credential: login}
defaults: {}
`))
	stored := vault.New(filepath.Dir(path))
	if _, err := stored.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	for role, value := range map[string]string{config.RoleClientID: "client", config.RoleRefreshToken: "first-refresh-token"} {
		if err := stored.Set("login", role, value, nil); err != nil {
			t.Fatal(err)
		}
	}
	approveFixture(t, stored, registry, path)
	return registry, grants, path
}

// A refresh token the provider rotated during a call in the vault process is in the vault afterwards, stored
// there without a request to the process itself, and the access token serves the next caller.
func TestVaultProcessStoresARotatedRefreshToken(t *testing.T) {
	registry, grants, path := rotatingFixture(t)
	for range 2 {
		if code, stdout, stderr := runRegistry(t, registry, "invoke", "tokens.items.get", "--config", path); code != exitOK ||
			stderr != "" {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	}
	if n := grants.Load(); n != 1 {
		t.Errorf("%d grants for two callers, want the second one to use the token of the first", n)
	}
	got, _, _, err := vault.New(filepath.Dir(path)).Get("login", config.RoleRefreshToken, offeringPassphrase("s3cret-phrase"))
	if err != nil || got != "second-refresh-token" {
		t.Errorf("the vault holds %q, %v, want the rotated refresh token", got, err)
	}
}
