package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A tool that changes data says with an unusable answer that the change may be in place; a reading one does
// not, and neither shows the answer.
func TestInvalidResponseOfAChangeSaysItMayBeApplied(t *testing.T) {
	for _, tt := range []struct {
		effect       capability.Effect
		confirmation capability.Confirmation
		hint         bool
	}{
		{capability.EffectRead, capability.ConfirmationNone, false},
		{capability.EffectCreate, capability.ConfirmationRequired, true},
	} {
		t.Run(string(tt.effect), func(t *testing.T) {
			registry := capability.NewRegistry()
			handler := capability.Handler(func(context.Context, *config.Resolved, *secret.Resolver,
				*redact.Redactor, json.RawMessage) (any, error) {
				return map[string]any{"unexpected": true}, nil
			})
			if err := registry.Register("fake", capability.Operation{
				Descriptor: testDescriptor("fake.pages.run", tt.effect, tt.confirmation), Handler: handler}); err != nil {
				t.Fatal(err)
			}
			cfg := config.New()
			cfg.Services["fake"] = config.Service{Provider: "fake", BaseURL: "https://example.invalid"}
			cfg.Credentials["account"] = config.Credential{Type: config.CredentialTypeKeyring}
			cfg.Connections["primary"] = config.Connection{Service: "fake", Credential: "account",
				Effects: []config.Effect{config.Effect(tt.effect)}}
			_, err := New(registry, cfg, nil, nil).Invoke(context.Background(), InvokeRequest{
				Operation: "fake.pages.run", Arguments: json.RawMessage(`{"id":"7"}`), Confirmed: true,
			})
			var invalid *InvalidProviderResponseError
			if !errors.As(err, &invalid) {
				t.Fatalf("Invoke() error = %T %v, want *InvalidProviderResponseError", err, err)
			}
			if got := strings.Contains(err.Error(), "may have been applied, read the current state"); got != tt.hint {
				t.Errorf("Invoke() error = %q, hint %v, want %v", err, got, tt.hint)
			}
			if strings.Contains(err.Error(), "unexpected") {
				t.Errorf("error carries the answer: %q", err)
			}
		})
	}
}
