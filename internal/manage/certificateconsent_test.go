package manage

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// selfSignedPEM is a certificate of its own that names issuer.
func selfSignedPEM(t *testing.T, issuer string) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: issuer},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// trusting is cfg with the service of connection name at address, if any, trusting certs.
func trusting(cfg *config.Config, name, address, certs string) *config.Config {
	out := cfg.Clone()
	service := out.Services["s-"+name]
	if address != "" {
		service.BaseURL = address
	}
	service.CACertificates = certs
	out.Services["s-"+name] = service
	return out
}

func approveAll(t *testing.T, w approvalWorld, cfg *config.Config) {
	t.Helper()
	if _, _, err := approval.Approve(context.Background(), cfg, w.v, nil); err != nil {
		t.Fatal(err)
	}
}

// No policy approves a connection whose extra certificates nobody agreed to for its address, whatever else
// the change holds.
func TestNoPolicyApprovesUnconfirmedCertificates(t *testing.T) {
	one, two := selfSignedPEM(t, "one"), selfSignedPEM(t, "two")
	const moved = "https://moved.example.test"
	tests := map[string]struct {
		before func(*config.Config) *config.Config
		change func(*config.Config) *config.Config
	}{
		"added":                {nil, func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }},
		"added with a move":    {nil, func(c *config.Config) *config.Config { return trusting(c, "a", moved, one) }},
		"replaced":             {func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }, func(c *config.Config) *config.Config { return trusting(c, "a", "", two) }},
		"one of two removed":   {func(c *config.Config) *config.Config { return trusting(c, "a", "", one+two) }, func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }},
		"removed":              {func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }, func(c *config.Config) *config.Config { return trusting(c, "a", "", "") }},
		"removed with a move":  {func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }, func(c *config.Config) *config.Config { return trusting(c, "a", moved, "") }},
		"kept for a new place": {func(c *config.Config) *config.Config { return trusting(c, "a", "", one) }, func(c *config.Config) *config.Config { return trusting(c, "a", moved, one) }},
		"added with a permission": {nil, func(c *config.Config) *config.Config {
			out := trusting(c, "a", "", one)
			widen(out, "a")
			return out
		}},
	}
	for name, tt := range tests {
		for _, policy := range []ApprovalPolicy{ApprovalSweepNewlyOpened, ApprovalDirectOnly} {
			for _, direct := range []string{"", "a"} {
				w := newApprovalWorld(t)
				cfg := w.base
				if tt.before != nil {
					cfg = tt.before(cfg)
					approveAll(t, w, cfg)
				}
				before, after := SnapshotApprovals(w.v, cfg), tt.change(cfg)
				res := ApproveAfterChange(context.Background(), w.v, before, after, direct, policy)
				if len(res.Approved) != 0 || !reflect.DeepEqual(w.open(t, after), []string{"a"}) {
					t.Errorf("%s, policy %v, direct %q: %+v, want a left open", name, policy, direct, res)
				}
				if policy == ApprovalSweepNewlyOpened && !reflect.DeepEqual(res.CertificatesOpen, []string{"a"}) {
					t.Errorf("%s, direct %q: CertificatesOpen = %v, want a", name, direct, res.CertificatesOpen)
				}
			}
		}
	}
}

// A new connection is approved by its save only where a person already agreed to the certificates of its
// service for that address.
func TestNewConnectionNeedsConfirmedCertificates(t *testing.T) {
	certs := selfSignedPEM(t, "device")
	for _, confirmed := range []bool{false, true} {
		w := newApprovalWorld(t)
		cfg := trusting(w.base, "a", "", certs)
		if confirmed {
			approveAll(t, w, cfg)
		}
		before, after := SnapshotApprovals(w.v, cfg), cfg.Clone()
		after.Connections["fresh"] = config.Connection{Service: "s-a", Credential: "c-b",
			Effects: []config.Effect{config.EffectRead}}
		res := ApproveAfterChange(context.Background(), w.v, before, after, "fresh", ApprovalDirectOnly)
		if got := len(res.Approved) == 1; got != confirmed {
			t.Errorf("confirmed %v: %+v", confirmed, res)
		}
		if !confirmed && (res.StayedOpen != "fresh" || !strings.Contains(res.StayReason, "certificates")) {
			t.Errorf("result = %+v, want fresh open for the certificates", res)
		}
	}
}

// Another change of the only connection of a service leaves its confirmed certificates confirmed.
func TestOtherChangesKeepCertificatesConfirmed(t *testing.T) {
	for _, policy := range []ApprovalPolicy{ApprovalSweepNewlyOpened, ApprovalDirectOnly} {
		w := newApprovalWorld(t)
		cfg := trusting(w.base, "a", "", selfSignedPEM(t, "device"))
		approveAll(t, w, cfg)
		before, after := SnapshotApprovals(w.v, cfg), cfg.Clone()
		widen(after, "a")
		res := ApproveAfterChange(context.Background(), w.v, before, after, "a", policy)
		if !reflect.DeepEqual(res.Approved, []string{"a"}) || len(res.CertificatesOpen) != 0 {
			t.Errorf("policy %v: %+v, want a approved", policy, res)
		}
	}
}

// Certificates a person replaced are confirmed no longer, even while the vault still holds an approval with them.
func TestReplacedCertificatesAreNoLongerConfirmed(t *testing.T) {
	w := newApprovalWorld(t)
	base := w.base.Clone()
	second := base.Connections["b"]
	second.Service = "s-a"
	base.Connections["b"] = second
	one := trusting(base, "a", "", selfSignedPEM(t, "one"))
	approveAll(t, w, one)
	two := trusting(base, "a", "", selfSignedPEM(t, "two"))
	delete(two.Connections, "b")
	if _, _, err := approval.Approve(context.Background(), two, w.v, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	back := one.Clone()
	delete(back.Connections, "b")
	after := back.Clone()
	after.Connections["fresh"] = config.Connection{Service: "s-a", Credential: "c-b",
		Effects: []config.Effect{config.EffectRead}}
	res := ApproveAfterChange(context.Background(), w.v, SnapshotApprovals(w.v, back), after, "fresh", ApprovalSweepNewlyOpened)
	if len(res.Approved) != 0 {
		t.Errorf("approved %v for certificates that were replaced", res.Approved)
	}
}

// A yes approves exactly the connections the question named: what it showed, for the address it showed.
func TestConsentApprovesWhatItShowed(t *testing.T) {
	w := newApprovalWorld(t)
	base := w.base.Clone()
	for _, name := range []string{"b", "c"} {
		conn := base.Connections[name]
		conn.Service = "s-a"
		base.Connections[name] = conn
	}
	approveAll(t, w, base)
	// c is open for a permission before the service changes.
	saved := base.Clone()
	widen(saved, "c")
	certs := selfSignedPEM(t, "device")
	changed := trusting(saved, "a", "https://moved.example.test", certs)

	consent := CertificateConsentFor(w.v, saved, changed, "s-a")
	if !reflect.DeepEqual(consent.Connections, []string{"a", "b"}) || consent.Address != "https://moved.example.test" ||
		len(consent.Certificates) != 1 || consent.Certificates[0].Issuer != "CN=device" {
		t.Fatalf("consent = %+v, want a and b at the new address", consent)
	}
	before := SnapshotApprovals(w.v, saved)
	for what, other := range map[string]*config.Config{
		"another certificate": trusting(saved, "a", "https://moved.example.test", selfSignedPEM(t, "device")),
		"another address":     trusting(saved, "a", "https://other.example.test", certs),
		"one more":            trusting(saved, "a", "https://moved.example.test", certs+selfSignedPEM(t, "more")),
	} {
		if res := ApproveConsented(context.Background(), w.v, before, other, consent); len(res.Approved) != 0 {
			t.Errorf("%s: approved %v, want nothing beyond what was shown", what, res.Approved)
		}
	}
	wider := changed.Clone()
	widen(wider, "a")
	if res := ApproveConsented(context.Background(), w.v, before, wider, consent); !reflect.DeepEqual(res.Approved, []string{"b"}) {
		t.Errorf("approved %v, want only b: a also got a permission", res.Approved)
	}
	res := ApproveConsented(context.Background(), w.v, before, changed, consent)
	if !reflect.DeepEqual(res.Approved, []string{"a"}) || !reflect.DeepEqual(w.open(t, changed), []string{"c"}) {
		t.Errorf("approved %v, open %v, want a approved and c still open", res.Approved, w.open(t, changed))
	}
}

// A connection already open for nothing but certificates is approved with the ones the person agreed to.
func TestConsentReplacesUnconfirmedCertificates(t *testing.T) {
	w := newApprovalWorld(t)
	saved := trusting(w.base, "a", "", selfSignedPEM(t, "unknown"))
	changed := trusting(w.base, "a", "", selfSignedPEM(t, "device"))
	consent := CertificateConsentFor(w.v, saved, changed, "s-a")
	res := ApproveConsented(context.Background(), w.v, SnapshotApprovals(w.v, saved), changed, consent)
	if !reflect.DeepEqual(res.Approved, []string{"a"}) || len(w.open(t, changed)) != 0 {
		t.Errorf("approved %v, open %v, want a approved", res.Approved, w.open(t, changed))
	}
}

// There is nothing to ask where the certificates and the address stay, where the certificates go, and where
// no approval binds a connection.
func TestConsentAsksOnlyForSomethingToApprove(t *testing.T) {
	w := newApprovalWorld(t)
	trusted := trusting(w.base, "a", "", selfSignedPEM(t, "device"))
	plain := vault.New(t.TempDir())
	vaulttest.Unencrypted(t, filepath.Dir(plain.Dir()))
	if err := plain.Set("c-a", "token", "synthetic-a", nil); err != nil {
		t.Fatal(err)
	}
	for name, consent := range map[string]CertificateConsent{
		"nothing changed":        CertificateConsentFor(w.v, trusted, trusted, "s-a"),
		"removed":                CertificateConsentFor(w.v, trusted, w.base, "s-a"),
		"address without any":    CertificateConsentFor(w.v, w.base, trusting(w.base, "a", "https://moved.example.test", ""), "s-a"),
		"an unencrypted vault":   CertificateConsentFor(plain, w.base, trusted, "s-a"),
		"a vault not yet there":  CertificateConsentFor(vault.New(t.TempDir()), w.base, trusted, "s-a"),
		"no vault":               CertificateConsentFor(nil, w.base, trusted, "s-a"),
		"a service without name": CertificateConsentFor(w.v, w.base, trusted, "s-none"),
	} {
		if len(consent.Connections) != 0 || consent.Ask {
			t.Errorf("%s: asks for %+v", name, consent)
		}
	}
}
