package manage

import (
	"context"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

func noSecretConfig(names ...string) *config.Config {
	cfg := config.New()
	cfg.Credentials["cred"] = config.Credential{Type: config.CredentialTypeVault}
	for _, name := range names {
		cfg.Services["s-"+name] = config.Service{Provider: "bookstack", BaseURL: "https://" + name + ".example.test"}
		cfg.Connections[name] = config.Connection{Service: "s-" + name, Credential: "cred",
			Effects: []config.Effect{config.EffectRead}}
	}
	return cfg
}

// The first secret of a credential approves what the same change created, and never a connection that was
// there before and read the credential without a secret: nobody saw where that one sends it.
func TestFirstSecretLeavesAnExistingConnectionOpen(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T) *vault.Vault
	}{
		{"no vault yet", func(t *testing.T) *vault.Vault { return vault.New(t.TempDir()) }},
		{"vault without an entry for the credential", func(t *testing.T) *vault.Vault {
			v := vault.New(t.TempDir())
			if err := v.Set("other", "token", "synthetic-other", func(string) (string, error) { return approvalPassphrase, nil }); err != nil {
				t.Fatal(err)
			}
			return v
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := tt.setup(t)
			existing := noSecretConfig("foreign")
			before := SnapshotApprovals(v, existing)
			if !before.Valid() {
				t.Fatal("SnapshotApprovals() is not valid")
			}
			offer := func(string) (string, error) { return approvalPassphrase, nil }
			if err := v.Set("cred", "token", "synthetic-new", offer); err != nil {
				t.Fatal(err)
			}
			after := noSecretConfig("foreign", "fresh")
			res := ApproveAfterChange(context.Background(), v, before, after, "fresh", ApprovalSweepNewlyOpened)
			if !reflect.DeepEqual(res.Approved, []string{"fresh"}) {
				t.Errorf("Approved = %v, want only the connection the change created", res.Approved)
			}
			if !reflect.DeepEqual(res.SecretStored, []string{"foreign"}) {
				t.Errorf("SecretStored = %v, want foreign", res.SecretStored)
			}
			report, err := approval.Pending(after, v)
			if err != nil {
				t.Fatal(err)
			}
			if _, open := OpenChange(report, "foreign"); !open {
				t.Error("foreign is approved, want it open")
			}
		})
	}
}

// Replacing a secret that is already stored behaves as before: the connection stays approved and nothing
// is left open on account of a first secret.
func TestReplacingASecretKeepsTheConnectionApproved(t *testing.T) {
	cfg := config.New(roleCatalog{})
	cfg.Services["s-a"] = config.Service{Provider: "wiki", BaseURL: "https://a.example.test"}
	cfg.Credentials["c-a"] = config.Credential{Type: config.CredentialTypeVault}
	cfg.Connections["a"] = config.Connection{Service: "s-a", Credential: "c-a", Effects: []config.Effect{config.EffectRead}}
	v := vault.New(t.TempDir())
	if err := v.Set("c-a", "token-id", "synthetic-old", func(string) (string, error) { return approvalPassphrase, nil }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := approval.Approve(context.Background(), cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	svc := New(nil, &vaultSecrets{fakeSecrets: *newFakeSecrets(), v: v}, connlog.SurfaceTUI, nil).WithVaultProcessSupport(false)
	out, err := svc.SetSecret(context.Background(), cfg, SecretWrite{Name: "c-a", Entry: cfg.Credentials["c-a"],
		Role: "token-id", Value: "synthetic-new", Approval: ApprovalSweepNewlyOpened})
	if err != nil {
		t.Fatalf("SetSecret() = %v", err)
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Open) != 0 || len(out.Approval.SecretStored) != 0 || out.Approval.StayedOpen != "" {
		t.Errorf("open = %v, outcome %+v, want a approved and nothing left open", report.Open, out.Approval)
	}
}
