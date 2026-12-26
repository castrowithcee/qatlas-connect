package provider_test

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/manage/managetest"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// An extra certificate the server does not need keeps its connection open, and encrypting succeeds.
func TestEncryptLeavesAnUnneededCertificateOpen(t *testing.T) {
	url, certificates := provider.SystemTrustedDevice(t)
	cfg := config.New()
	cfg.Services["wiki"] = config.Service{Provider: "bookstack", BaseURL: url, CACertificates: certificates}
	cfg.Credentials["reader"] = config.Credential{Type: config.CredentialTypeVault}
	cfg.Connections["wiki"] = config.Connection{Service: "wiki", Credential: "reader",
		Effects: []config.Effect{config.EffectRead}}
	v := vault.New(t.TempDir())
	if err := v.Encrypt("synthetic-passphrase"); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("reader", "token", "synthetic-token", nil); err != nil {
		t.Fatal(err)
	}
	res := manage.ApproveOnEncrypt(context.Background(), managetest.Proof(t), v, func() (*config.Config, error) { return cfg, nil })
	if res.ApproveErr != nil || len(res.Approved) != 0 || len(res.Certificates) != 1 ||
		res.Certificates[0].Verdict != manage.CertificatesNotNeeded {
		t.Errorf("ApproveOnEncrypt() = %+v, want the connection left open", res)
	}
}
