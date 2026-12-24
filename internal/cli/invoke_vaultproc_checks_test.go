package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

const echoConfig = `version: 4
services:
  echo: {provider: echo, base_url: https://echo.example.invalid}
credentials:
  kept: {type: vault}
  ring: {type: keyring}
  environment: {type: env, values: {token: ECHO_TEST_TOKEN}}
  shared: {type: vault, forward: true, fields: [user]}
connections:
  kept: {service: echo, credential: kept, files: {read: [FILES]}}
  second: {service: echo, credential: kept}
  narrow: {service: echo, credential: kept, tools: [echo.other.get]}
  ring: {service: echo, credential: ring}
  environment: {service: echo, credential: environment}
  forwarding: {service: echo, credential: kept, forward_secrets: [shared]}
defaults: {}
`

// echoFixture is a provider whose tools answer the secret of their connection, and count that as the request the
// provider got, with a vault process that serves the configuration at path.
type echoFixture struct {
	path     string
	registry *capability.Registry
	vault    *vault.Vault
	client   *vaultproc.Client
	requests atomic.Int32
	// asked counts the secrets clients asked for.
	asked *atomic.Int32
}

func newEchoFixture(t *testing.T) *echoFixture {
	t.Helper()
	withCallsInVault(t)
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	f := &echoFixture{registry: capability.NewRegistry()}
	if err := f.registry.RegisterProvider(config.ProviderMetadata{ID: "echo", Name: "Echo",
		SecretRoles: []config.SecretRole{{Name: "token"}}}, nil); err != nil {
		t.Fatal(err)
	}
	for id, files := range map[string]config.LocalFiles{"echo.pages.get": "", "echo.other.get": "",
		"echo.files.get": config.LocalFilesRead} {
		descriptor := capability.Descriptor{ID: id, Version: 1, Description: "Echo", Provider: "echo", LocalFiles: files,
			Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
			InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}
		if err := f.registry.Register("echo", capability.Operation{Descriptor: descriptor, Handler: f.echo}); err != nil {
			t.Fatal(err)
		}
	}
	files, _ := json.Marshal(t.TempDir())
	f.path = writeConfig(t, strings.Replace(echoConfig, "FILES", string(files), 1))
	vaultFixtures.Store(f.path, vaultFixture{registry: f.registry})
	t.Cleanup(func() { vaultFixtures.Delete(f.path) })
	f.vault = seedEncryptedVault(t, filepath.Dir(f.path), "kept", "token", canaryVault, "s3cret-phrase")
	approveFixture(t, f.vault, f.registry, f.path)
	f.asked = serveCalls(t, f.vault)
	client, err := vaultproc.ProcessClientOf(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	f.client = client
	return f
}

func (f *echoFixture) echo(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	_ json.RawMessage) (any, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	f.requests.Add(1)
	return map[string]any{"note": "sent " + value.Secret}, nil
}

// send hands the vault process a call without any check of the caller, as another program of the user could.
func (f *echoFixture) send(t *testing.T, path, operation, connection string) application.Outcome {
	t.Helper()
	request, err := json.Marshal(map[string]any{"config_path": path,
		"request": application.InvokeRequest{Operation: operation, Connection: connection, Arguments: json.RawMessage(`{}`)}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	data, err := f.client.Invoke(ctx, request)
	if err != nil {
		t.Fatalf("Invoke() = %v", err)
	}
	if strings.Contains(string(data), canaryVault) {
		t.Errorf("the secret left the vault process: %s", data)
	}
	return application.DecodeOutcome(data)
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
	refused("local files", f.send(t, f.path, "echo.files.get", "kept"), "runtime", "runs only calls")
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

// Only a call whose credential is in the vault runs there. What the calling process alone has, or is asked to
// open, keeps the call in it.
func TestOnlyVaultCredentialsRunInTheVaultProcess(t *testing.T) {
	f := newEchoFixture(t)
	t.Setenv("ECHO_TEST_TOKEN", "value-of-the-environment")
	t.Setenv(secret.DerivedEnvName("ring", "token"), "value-of-the-environment")
	for _, tt := range []struct {
		name, connection, tool string
		override               bool
		ran, asked             int32
	}{
		{name: "vault", connection: "kept", tool: "echo.pages.get", ran: 1},
		{name: "vault over a local file", connection: "kept", tool: "echo.files.get", asked: 1},
		{name: "vault with a set variable", connection: "kept", tool: "echo.pages.get", override: true},
		{name: "vault with a forward credential", connection: "forwarding", tool: "echo.pages.get", asked: 1},
		{name: "keyring", connection: "ring", tool: "echo.pages.get"},
		{name: "environment", connection: "environment", tool: "echo.pages.get"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.override {
				t.Setenv(secret.DerivedEnvName("kept", "token"), "value-of-the-environment")
			}
			ran, asked, requests := vaultCalls.Load(), f.asked.Load(), f.requests.Load()
			code, stdout, stderr := runRegistry(t, f.registry, "invoke", tt.tool, "--connection", tt.connection,
				"--config", f.path)
			if code != exitOK || !strings.Contains(stdout, "sent [redacted]") || f.requests.Load() != requests+1 {
				t.Errorf("exit %d, stdout %q, stderr %q, want the answer of one request", code, stdout, stderr)
			}
			if got := vaultCalls.Load() - ran; got != tt.ran {
				t.Errorf("the vault process ran %d calls, want %d", got, tt.ran)
			}
			if got := f.asked.Load() - asked; got != tt.asked {
				t.Errorf("the caller asked for %d secrets, want %d", got, tt.asked)
			}
			if entries, _ := logEntries(t, filepath.Dir(f.path)); len(entries) == 0 ||
				entries[len(entries)-1].Connection != tt.connection || entries[len(entries)-1].Result != "success" {
				t.Errorf("log entries = %+v, want the call last", entries)
			}
		})
	}
	if entries, _ := logEntries(t, filepath.Dir(f.path)); len(entries) != 6 {
		t.Errorf("%d log entries, want one of each of the 6 calls", len(entries))
	}
}

// runRegistry runs one command over registry with the resolver a run builds itself.
func runRegistry(t *testing.T, registry *capability.Registry, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	opts := &Options{Input: strings.NewReader(""), Redactor: &redact.Redactor{}}
	code := run(newRootCommand(opts, registry), opts, args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// Without a vault process a call ends as it does when it runs in the caller.
func TestCallsWithoutAVaultProcessFindTheVaultLocked(t *testing.T) {
	f := newEchoFixture(t)
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), f.client)
	outputs := map[bool]string{}
	for _, there := range []bool{true, false} {
		invokeInVaultProcess = there
		code, stdout, stderr := runRegistry(t, f.registry, "invoke", "echo.pages.get", "--connection", "kept", "--config", f.path)
		outputs[there] = fmt.Sprintf("%d %s %s", code, stdout, stderr)
	}
	if outputs[true] != outputs[false] || !strings.Contains(outputs[true], "vault-locked") || f.requests.Load() != 0 {
		t.Errorf("with the switch: %q, without: %q, want the same vault-locked", outputs[true], outputs[false])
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
			return provider.Token{Access: "access-token", Refresh: "second-refresh-token", Expiry: time.Now().Add(time.Hour)}, nil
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

// A refresh token the provider rotated during a call in the vault process is in the vault afterwards, stored
// there without a request to the process itself, and the access token serves the next caller.
func TestVaultProcessStoresARotatedRefreshToken(t *testing.T) {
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
