package approval

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A lapseStep changes the fixture around the approval of the model "wiki-write".
type lapseStep = func(*testing.T, *config.Config, *vault.Vault)

type lapseCase struct {
	name          string
	before, after lapseStep
	lapsed        bool
}

func limitStep(at string) lapseStep {
	return func(_ *testing.T, cfg *config.Config, _ *vault.Vault) { setLimit(cfg, "wiki-write", at) }
}

func disabledStep(disabled bool) lapseStep {
	return func(_ *testing.T, cfg *config.Config, _ *vault.Vault) { setDisabled(cfg, "wiki-write", disabled) }
}

func removeEntry(t *testing.T, _ *config.Config, v *vault.Vault) {
	if _, err := v.Delete("writer", "token", nil); err != nil {
		t.Fatal(err)
	}
}

func storeEntryAnew(t *testing.T, cfg *config.Config, v *vault.Vault) {
	removeEntry(t, cfg, v)
	if err := v.Set("writer", "token", "synthetic-new", nil); err != nil {
		t.Fatal(err)
	}
}

func switchFromVault(_ *testing.T, cfg *config.Config, _ *vault.Vault) {
	connection := cfg.Connections["wiki-write"]
	connection.Credential = "desk"
	cfg.Connections["wiki-write"] = connection
}

func removeModel(_ *testing.T, cfg *config.Config, _ *vault.Vault) {
	delete(cfg.Connections, "wiki-write")
}

func revokeModel(t *testing.T, _ *config.Config, v *vault.Vault) {
	if _, _, err := Revoke(context.Background(), v, []string{"wiki-write"}); err != nil {
		t.Fatal(err)
	}
}

func lapseCases() []lapseCase {
	return []lapseCase{
		{name: "unchanged"},
		{name: "limit ahead", before: limitStep("2040-01-01T00:00:00Z")},
		{name: "limit set since, past", after: limitStep("2020-01-01T00:00:00Z"), lapsed: true},
		{name: "unreadable limit", after: limitStep("not a time"), lapsed: true},
		{name: "approved limit past, lifted since", before: limitStep("2020-01-01T00:00:00Z"), after: limitStep(""),
			lapsed: true},
		{name: "disabled since", after: disabledStep(true), lapsed: true},
		{name: "approved disabled, switched on since", before: disabledStep(true), after: disabledStep(false),
			lapsed: true},
		{name: "removed", after: removeModel, lapsed: true},
		{name: "switched away from the vault", after: switchFromVault, lapsed: true},
		{name: "approval revoked", after: revokeModel, lapsed: true},
		{name: "credential entry removed", after: removeEntry, lapsed: true},
		{name: "credential stored anew", after: storeEntryAnew, lapsed: true},
	}
}

// Both readers of the rule of a lapsed model, the warning of LapsedModels and the approval with an agent
// token, answer the same for every way a model can lapse.
func TestAModelLapsesTheSameForTheWarningAndTheTokenApproval(t *testing.T) {
	for _, tc := range lapseCases() {
		t.Run(tc.name, func(t *testing.T) {
			cfg, v := fixture(t)
			if tc.before != nil {
				tc.before(t, cfg, v)
			}
			if _, _, err := Approve(context.Background(), cfg, v, nil); err != nil {
				t.Fatal(err)
			}
			token, err := v.CreateToken("agent", []string{"wiki-write"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.after != nil {
				tc.after(t, cfg, v)
			}
			var want []string
			if tc.lapsed {
				want = []string{"wiki-write"}
			}
			assertLapsed(t, cfg, v, token, want)
		})
	}
}

func assertLapsed(t *testing.T, cfg *config.Config, v *vault.Vault, token vault.Token, want []string) {
	t.Helper()
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	warned, err := LapsedModels(cfg, v, token, now)
	if err != nil || !slices.Equal(warned, want) {
		t.Errorf("LapsedModels() = %v, %v, want %v", warned, err, want)
	}
	scopes, err := VaultScopes(cfg)
	if err != nil {
		t.Fatal(err)
	}
	result, err := v.ApproveWithTokenConnections(token.Value, scopes, ConnectionIDs(cfg),
		ListedOnlyTools(cfg, scopes), nil, now)
	if err != nil || !slices.Equal(result.Lapsed, want) {
		t.Errorf("token approval Lapsed = %v, %v, want %v", result.Lapsed, err, want)
	}
}
