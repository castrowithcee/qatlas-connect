package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const identifierTestConfig = `version: 4
services:
  code: {provider: code, base_url: https://code.example.invalid}
  files: {provider: files, base_url: https://files.example.invalid}
credentials:
  reader: {type: keyring}
connections:
  code: {service: code, credential: reader}
  files: {service: files, credential: reader}
defaults: {}
`

// identifierTestRegistry has a tool that resolves the user identifier and the password of its connection, and
// one of another provider whose result holds both words.
func identifierTestRegistry(t *testing.T) *capability.Registry {
	t.Helper()
	registry := capability.NewRegistry()
	add := func(id string, roles []config.SecretRole, handler capability.Handler) {
		if err := registry.RegisterProvider(config.ProviderMetadata{ID: id, Name: id, SecretRoles: roles}, nil); err != nil {
			t.Fatal(err)
		}
		descriptor := capability.Descriptor{
			ID: id + ".items.get", Version: 1, Description: "Read an item", Provider: id,
			Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
			InputSchema:  json.RawMessage(`{"type":"object","additionalProperties":false}`),
			OutputSchema: json.RawMessage(`{"type":"object"}`),
		}
		if err := registry.Register(id, capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
			t.Fatal(err)
		}
	}
	add("code", nil, func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor,
		json.RawMessage) (any, error) {
		return map[string]any{"path": "src/workdesk/index.ts", "note": "tidy-sample-phrase"}, nil
	})
	add("files", []config.SecretRole{{Name: "user-id", Identifier: true}, {Name: "app-password"}},
		func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
			_ json.RawMessage) (any, error) {
			for _, role := range []string{"user-id", "app-password"} {
				if _, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, role); err != nil {
					return nil, err
				}
			}
			return map[string]any{"ok": true}, nil
		})
	return registry
}

// A call through one connection redacts its password from the later results of every other connection, but
// leaves the plain user identifier in them alone.
func TestMCPKeepsAUserIdentifierInLaterResults(t *testing.T) {
	env := map[string]string{
		secret.DerivedEnvName("reader", "user-id"):      "workdesk",
		secret.DerivedEnvName("reader", "app-password"): "tidy-sample-phrase",
	}
	red := &redact.Redactor{}
	options := &Options{Config: writeConfig(t, identifierTestConfig), Redactor: red,
		Secrets: secret.NewWith(func(name string) string { return env[name] }, secret.NewMemoryStore(), nil, red)}
	registry := identifierTestRegistry(t)
	call := func(operation string) string {
		out, _ := runMCPLines(t, registry, options,
			[]string{mcpLogCall("1", "invoke", `{"operation":"`+operation+`"}`)})
		return out["1"]
	}

	before := call("code.items.get")
	if got := call("files.items.get"); strings.Contains(got, `"isError":true`) {
		t.Fatalf("files.items.get = %s", got)
	}
	after := call("code.items.get")

	if !strings.Contains(before, "src/workdesk/index.ts") || !strings.Contains(after, "src/workdesk/index.ts") {
		t.Errorf("before = %s, after = %s, want the path unchanged in both", before, after)
	}
	if strings.Contains(after, "tidy-sample-phrase") {
		t.Errorf("after = %s, want the password redacted", after)
	}
}
