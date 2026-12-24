package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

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
  lent: {type: keyring, forward: true, fields: [user]}
connections:
  kept: {service: echo, credential: kept, files: {read: [FILES]}}
  second: {service: echo, credential: kept}
  narrow: {service: echo, credential: kept, tools: [echo.other.get]}
  ring: {service: echo, credential: ring}
  environment: {service: echo, credential: environment}
  forwarding: {service: echo, credential: kept, effects: [read, update], forward_secrets: [shared, lent]}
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
	// sent is what the last request carried.
	sent atomic.Value
	// asked counts the secrets clients asked for.
	asked *atomic.Int32
}

var echoProvider = config.ProviderMetadata{ID: "echo", Name: "Echo",
	SecretRoles: []config.SecretRole{{Name: "token"}, {Name: "second", Optional: true}}}

// canaryShared is the secret of the forward credential in the vault.
const canaryShared = "canary-of-the-shared-credential"

func newEchoFixture(t *testing.T) *echoFixture {
	t.Helper()
	files, _ := json.Marshal(t.TempDir())
	return newEchoFixtureOf(t, strings.Replace(echoConfig, "FILES", string(files), 1))
}

func newEchoFixtureOf(t *testing.T, content string) *echoFixture {
	t.Helper()
	withCallsInVault(t)
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	f := &echoFixture{registry: capability.NewRegistry()}
	if err := f.registry.RegisterProvider(echoProvider, nil); err != nil {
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
	if err := f.registry.Register("echo", capability.Operation{Descriptor: forwardingDescriptor(), Handler: f.echo}); err != nil {
		t.Fatal(err)
	}
	f.path = writeConfig(t, content)
	vaultFixtures.Store(f.path, vaultFixture{registry: f.registry})
	t.Cleanup(func() { vaultFixtures.Delete(f.path) })
	f.vault = seedEncryptedVault(t, filepath.Dir(f.path), "kept", "token", canaryVault, "s3cret-phrase")
	if err := f.vault.Set("shared", "user", canaryShared, nil); err != nil {
		t.Fatal(err)
	}
	approveFixture(t, f.vault, f.registry, f.path)
	f.asked = serveCalls(t, f.vault)
	client, err := vaultproc.ProcessClientOf(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	f.client = client
	return f
}

// forwardingDescriptor is a change whose argument secret names a forward credential.
func forwardingDescriptor() capability.Descriptor {
	return capability.Descriptor{ID: "echo.secrets.update", Version: 1, Description: "Echo", Provider: "echo",
		Risk: capability.Risk{Effect: capability.EffectUpdate, Idempotency: capability.IdempotencyIdempotent,
			Confirmation: capability.ConfirmationRequired, DataSensitivity: "test"},
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"secret":{"type":"string"}}}`),
		OutputSchema: json.RawMessage(`{"type":"object"}`),
		Arguments:    []capability.Argument{{Name: "secret", Description: "Forward credential", SecretRef: true}}}
}

// echo sends the values of the connection's credential and of the forward credential the arguments name.
func (f *echoFixture) echo(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
	arguments json.RawMessage) (any, error) {
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
	if err != nil {
		return nil, err
	}
	sent := value.Secret
	if second, found, err := secrets.ResolveOptional(ctx, resolved.Credential, resolved.Secrets, "second"); err != nil {
		return nil, err
	} else if found {
		sent += " " + second.Secret
	}
	var args struct {
		Secret string `json:"secret"`
		Refuse bool   `json:"refuse"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, err
	}
	if args.Secret != "" {
		fields, err := capability.ResolveSecretRef(ctx, resolved, secrets, args.Secret)
		if err != nil {
			return nil, err
		}
		sent += " " + fields["user"]
	}
	f.requests.Add(1)
	f.sent.Store(sent)
	if args.Refuse {
		return nil, provider.Fail("echo", "the provider refused "+sent)
	}
	return map[string]any{"note": "sent " + sent}, nil
}
