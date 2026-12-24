package manage

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// saveWorld is a credential fixture with a connection "docs" and an encrypted vault unlocked in this process.
type saveWorld struct {
	*credentialFixture
	t *testing.T
	v *vault.Vault
}

func newSaveWorld(t *testing.T) *saveWorld {
	t.Helper()
	f := newCredentialFixture(t)
	f.cfg.Services = map[string]config.Service{"svc": {Provider: "wiki", BaseURL: "https://wiki.example.test"}}
	f.cfg.Connections = map[string]config.Connection{"docs": {Service: "svc", Credential: "reader"}}
	if err := f.store.Save(f.cfg); err != nil {
		t.Fatal(err)
	}
	var err error
	if f.cfg, f.rev, err = f.svc.Load(); err != nil {
		t.Fatal(err)
	}
	w := &saveWorld{credentialFixture: f, t: t, v: draftVault(t)}
	f.secrets.vault = w.v
	f.secrets.entries["reader.token-id"] = "synthetic-token-id"
	return w
}

// with returns the configuration after change.
func (w *saveWorld) with(change func(*config.Config) error) *config.Config {
	w.t.Helper()
	cand := w.cfg.Clone()
	if err := change(cand); err != nil {
		w.t.Fatal(err)
	}
	return cand
}

// withConnection is the configuration with a second connection.
func (w *saveWorld) withConnection() *config.Config {
	return w.with(func(c *config.Config) error {
		return c.SetConnection("second", config.Connection{Service: "svc", Credential: "reader"})
	})
}

// saveProbe is the probe of a method that saves the configuration or a secret.
func saveProbe(call func(*saveWorld, AdminProof) error) func(*testing.T) proofProbe {
	return func(t *testing.T) proofProbe {
		w := newSaveWorld(t)
		return proofProbe{dirs: []string{filepath.Dir(w.store.Path()), filepath.Dir(w.v.Dir())}, stored: w.secrets.entries,
			writes: true, call: func(proof AdminProof) error { return call(w, proof) }}
	}
}

var saveCalls = map[string]func(*saveWorld, AdminProof) error{
	"SetSecret": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SetSecret(w.t.Context(), proof, w.cfg, w.write("free", "token-id", canary, ApprovalNone))
		return err
	},
	"DeleteSecret": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.DeleteSecret(w.t.Context(), proof, w.cfg, w.write("reader", "token-id", "", ApprovalNone))
		return err
	},
	"CommitSecrets": func(w *saveWorld, proof AdminProof) error {
		cand := w.with(func(c *config.Config) error {
			return c.SetCredential("fresh", config.Credential{Provider: "wiki", Type: config.CredentialTypeKeyring})
		})
		return w.svc.CommitSecrets(proof, cand, w.rev, "fresh", false, []string{"token-id"},
			map[string]string{"token-id": canary}, nil)
	},
	"SaveConfig": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SaveConfig(proof, w.cfg, w.withConnection(), w.rev)
		return err
	},
	"CreateCredential": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.CreateCredential(proof, w.cfg, w.rev, w.newCredential("wiki", "fresh", config.CredentialTypeKeyring))
		return err
	},
	"DeleteCredential": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.DeleteCredential(w.t.Context(), proof, w.cfg, w.rev, "free")
		return err
	},
	"SavePayload": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SavePayload(proof, PayloadSave{Previous: w.cfg, Base: w.rev, Candidate: w.cfg.Clone(),
			Name: "shared", Editing: "shared", Roles: []string{"user"}, Values: map[string]string{"user": canary}})
		return err
	},
	"SaveForwardRelease": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SaveForwardRelease(proof, w.cfg, w.rev, "docs", []string{"shared"})
		return err
	},
	"SaveConnectionSetup": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SaveConnectionSetup(proof, w.cfg,
			ConnectionCandidate{Config: w.withConnection(), Name: "second"}, w.rev, nil, nil)
		return err
	},
	"SetServiceCertificates": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.SetServiceCertificates(proof, w.cfg, w.rev, "svc", selfSignedPEM(w.t, "device"))
		return err
	},
	"RecordConnections": func(w *saveWorld, proof AdminProof) error {
		_, err := w.svc.RecordConnections(proof, w.cfg, w.withConnection())
		return err
	},
}

func trustProbe(t *testing.T) proofProbe {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	_, cfg, rev := checkWorld(t, server.URL)
	store := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), browseCatalog{})
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	secrets := newFakeSecrets()
	secrets.vault = draftVault(t)
	svc := New(store, secrets, connlog.SurfaceTUI, nil).WithVaultProcessSupport(false)
	cfg, rev, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	check := svc.CheckServer(t.Context(), "personal", nil)
	return proofProbe{dirs: []string{filepath.Dir(store.Path()), filepath.Dir(secrets.vault.Dir())}, writes: true,
		call: func(proof AdminProof) error {
			_, err := svc.TrustServer(proof, cfg, rev, check)
			return err
		}}
}

func vaultSettingsProbe(t *testing.T) proofProbe {
	v := draftVault(t)
	svc := ForVault(nil, v, connlog.SurfaceCLI, nil).WithVaultProcessSupport(false)
	shown, err := v.Settings()
	if err != nil {
		t.Fatal(err)
	}
	next := shown
	next.RetentionDays++
	return proofProbe{dirs: []string{filepath.Dir(v.Dir())}, writes: true, call: func(proof AdminProof) error {
		_, err := svc.SetVaultSettings(t.Context(), proof, v, shown, next, "", "")
		return err
	}}
}

// agreeProbe stands a remembered yes in for a written file, since Agree writes only to memory.
func agreeProbe(t *testing.T) proofProbe {
	w := newSaveWorld(t)
	remembered := map[string]string{}
	consent := yesTo("https://wiki.example.test", selfSignedPEM(t, "device"))
	return proofProbe{stored: remembered, writes: true, call: func(proof AdminProof) error {
		err := w.svc.Agree(proof, consent)
		if len(w.svc.agreed.byAddresses) > 0 {
			remembered["agreed"] = "yes"
		}
		return err
	}}
}

func init() {
	for name, call := range saveCalls {
		proofProbes[name] = saveProbe(call)
	}
	proofProbes["TrustServer"] = trustProbe
	proofProbes["SetVaultSettings"] = vaultSettingsProbe
	proofProbes["Agree"] = agreeProbe
}
