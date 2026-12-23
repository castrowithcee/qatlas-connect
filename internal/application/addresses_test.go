package application

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// mailRegistry holds a provider without a base URL whose one tool reads its secret and opens a verified
// connection to both addresses of its service. reached counts the calls that got the secret.
func mailRegistry(t *testing.T, reached *int) *capability.Registry {
	t.Helper()
	address := func(purpose string, form config.AddressForm) config.AddressMetadata {
		return config.AddressMetadata{Purpose: purpose, Label: "Server", LabelDE: "Server", Help: "help", HelpDE: "Hilfe",
			Forms: []config.AddressFormMetadata{{Form: form}}}
	}
	reg := capability.NewRegistry()
	err := reg.RegisterProvider(config.ProviderMetadata{ID: "testmail", Name: "Test mail", NoBaseURL: true,
		Description:    "Test mail server",
		Addresses:      []config.AddressMetadata{address("receive", config.AddressIMAPS), address("send", config.AddressSMTPS)},
		DefaultEffects: []config.Effect{config.EffectRead}, SecretRoles: []config.SecretRole{{Name: "token"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	list := testDescriptor("testmail.pages.list", capability.EffectRead, capability.ConfirmationNone)
	list.Provider = "testmail"
	handler := func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
		_ json.RawMessage) (any, error) {
		value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token")
		if err != nil {
			return nil, err
		}
		*reached++
		for _, purpose := range []string{"receive", "send"} {
			address, ok := resolved.Address(purpose)
			if !ok {
				return nil, errors.New("no address to " + purpose)
			}
			conn, err := (&tls.Dialer{Config: provider.TLSConfig(ctx, provider.TrustOf(value), address.Host,
				address.Addr())}).DialContext(ctx, "tcp", address.Addr())
			if err != nil {
				return nil, err
			}
			_ = conn.Close()
		}
		return map[string]any{"ok": true}, nil
	}
	if err := reg.Register("testmail", capability.Operation{Descriptor: list, Handler: handler}); err != nil {
		t.Fatal(err)
	}
	return reg
}

// A provider with two addresses and no base URL runs once a person approved both; a change of either stops it
// before its secret leaves the vault.
func TestAServiceWithTwoAddressesRunsAsApproved(t *testing.T) {
	servers := []*httptest.Server{httptest.NewTLSServer(nil), httptest.NewTLSServer(nil)}
	for _, server := range servers {
		defer server.Close()
	}
	reached := 0
	reg := mailRegistry(t, &reached)
	cfg := config.New(reg)
	cfg.Services["mail"] = config.Service{Provider: "testmail",
		CACertificates: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: servers[0].Certificate().Raw})),
		Addresses: map[string]string{"receive": "imaps://" + servers[0].Listener.Addr().String(),
			"send": "smtps://" + servers[1].Listener.Addr().String()}}
	cfg.Credentials["key"] = config.Credential{Type: config.CredentialTypeVault, Provider: "testmail"}
	cfg.Connections["work"] = config.Connection{Service: "mail", Credential: "key"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	v := vault.New(filepath.Join(t.TempDir(), "vault"))
	if err := v.Set("key", "token", "synthetic-token", func(string) (string, error) { return "s3cret-phrase", nil }); err != nil {
		t.Fatal(err)
	}
	red := &redact.Redactor{}
	resolver := secret.NewWith(func(string) string { return "" }, nil, nil, red).WithVault(v, nil)
	invoke := func(cfg *config.Config) error {
		_, err := New(reg, cfg, resolver, red).Invoke(t.Context(), InvokeRequest{Operation: "testmail.pages.list", Connection: "work",
			Arguments: json.RawMessage(`{"id":"1"}`)})
		return err
	}
	refused := func(name string, cfg *config.Config) {
		t.Helper()
		before := reached
		if err := invoke(cfg); err == nil || !strings.Contains(err.Error(), "approv") || reached != before {
			t.Errorf("%s: Invoke() = %v with %d reads of the secret, want it refused before", name, err, reached-before)
		}
	}
	refused("never approved", cfg)
	if _, _, err := approval.Approve(t.Context(), cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	if err := invoke(cfg); err != nil || reached != 1 {
		t.Fatalf("Invoke() = %v, want both addresses reached", err)
	}
	moved := cfg.Clone()
	moved.Services["mail"].Addresses["send"] = "smtps://b.example.test:465"
	refused("one address moved", moved)
}
