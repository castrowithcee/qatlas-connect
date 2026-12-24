package manage

import (
	"crypto/tls"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// mailCatalog knows one provider without a base URL whose services receive at one address and send at another.
type mailCatalog struct{}

func (mailCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	all := mailCatalog{}.ProviderMetadataAll()
	return all[0], id == all[0].ID
}

func (mailCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	address := func(purpose string, forms ...config.AddressForm) config.AddressMetadata {
		m := config.AddressMetadata{Purpose: purpose, Label: "Server", LabelDE: "Server", Help: "help", HelpDE: "Hilfe"}
		for _, form := range forms {
			m.Forms = append(m.Forms, config.AddressFormMetadata{Form: form})
		}
		return m
	}
	return []config.ProviderMetadata{{ID: "testmail", Name: "Test mail", NoBaseURL: true,
		DefaultEffects: []config.Effect{config.EffectRead}, SecretRoles: []config.SecretRole{{Name: "token"}},
		Addresses: []config.AddressMetadata{address("receive", config.AddressIMAPS, config.AddressIMAPStartTLS),
			address("send", config.AddressSMTPS, config.AddressSMTPStartTLS)}}}
}

const receiveAt, sendAt = "imaps://a.example.test:993", "smtps://a.example.test:465"

// mailWorld is an encrypted, unlocked vault with the secret of the connection "work", approved at receiveAt and
// sendAt, and the service that manages its configuration.
func mailWorld(t *testing.T) (approvalWorld, *Service) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), mailCatalog{})
	cfg := store.New()
	cfg.Services["mail"] = config.Service{Provider: "testmail", Addresses: map[string]string{"receive": receiveAt, "send": sendAt}}
	cfg.Credentials["key"] = config.Credential{Type: config.CredentialTypeVault, Provider: "testmail"}
	cfg.Connections["work"] = config.Connection{Service: "mail", Credential: "key"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	v := vault.New(t.TempDir())
	if err := v.Set("key", "token", "synthetic-key", func(string) (string, error) { return approvalPassphrase, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Approve(cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	return approvalWorld{v: v, base: cfg}, New(store, nil, connlog.SurfaceTUI, nil)
}

// at is cfg with the mail service at the given addresses, trusting certs.
func at(cfg *config.Config, receive, send, certs string) *config.Config {
	out := cfg.Clone()
	service := out.Services["mail"]
	service.Addresses, service.CACertificates = map[string]string{"receive": receive, "send": send}, certs
	out.Services["mail"] = service
	return out
}

// mailDevice is serveDevice written as an address of form.
func mailDevice(t *testing.T, cert tls.Certificate, form config.AddressForm) string {
	t.Helper()
	return string(form) + strings.TrimPrefix(serveDevice(t, cert), "https")
}

// A changed address opens the connection. No save approves it in passing: neither one of the connection itself
// nor one that finds the change made by hand before.
func TestNoSaveApprovesAnAddressChangedBefore(t *testing.T) {
	w, _ := mailWorld(t)
	for name, moved := range map[string]*config.Config{
		"address": at(w.base, receiveAt, "smtps://b.example.test:465", ""), "port": at(w.base, "imaps://a.example.test:994", sendAt, ""),
		"encryption": at(w.base, receiveAt, "smtp+starttls://a.example.test:465", ""),
	} {
		if open := w.open(t, moved); !slices.Equal(open, []string{"work"}) {
			t.Fatalf("%s: open = %v, want the connection", name, open)
		}
		widened := moved.Clone()
		widen(widened, "work")
		for _, policy := range []ApprovalPolicy{ApprovalSweepNewlyOpened, ApprovalDirectOnly} {
			res := ApproveAfterChange(grantedProof(t), w.v, SnapshotApprovals(w.v, moved), widened, "work", policy)
			if len(res.Approved) != 0 || !strings.Contains(res.StayReason.String(), "address ") {
				t.Errorf("%s: ApproveAfterChange(%v) = %+v, want it open for the address", name, policy, res)
			}
		}
	}
}

// The extra certificates of a service are approved without a question only when each server is the person's own
// device and every certificate is needed by one of them.
func TestCheckCertificatesAtEveryAddress(t *testing.T) {
	one, onePEM := ownDevice(t, nil)
	two, twoPEM := ownDevice(t, nil)
	_, strayPEM := ownDevice(t, nil)
	receive, send := mailDevice(t, one, config.AddressIMAPS), mailDevice(t, two, config.AddressSMTPS)
	same := mailDevice(t, one, config.AddressSMTPS)
	for name, tt := range map[string]struct {
		receive, send, certs string
		want                 []CertificateVerdict
	}{
		"one device":                {receive, same, onePEM, []CertificateVerdict{CertificatesFit, CertificatesFit}},
		"two devices":               {receive, send, onePEM + twoPEM, []CertificateVerdict{CertificatesFit, CertificatesFit}},
		"a certificate too many":    {receive, send, onePEM + twoPEM + strayPEM, []CertificateVerdict{CertificatesOther, CertificatesOther}},
		"one is not trusted":        {receive, send, onePEM, []CertificateVerdict{CertificatesFit, CertificatesOther}},
		"one is not in the network": {receive, "smtps://203.0.113.7:465", onePEM, []CertificateVerdict{CertificatesFit, CertificatesPublicAddress}},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := mailWorld(t)
			cfg := at(w.base, tt.receive, tt.send, tt.certs)
			res := ApproveOnEncrypt(t.Context(), grantedProof(t), w.v, func() (*config.Config, error) { return cfg, nil })
			var got []CertificateVerdict
			for _, check := range res.Certificates {
				got = append(got, check.Verdict)
			}
			fits := !slices.ContainsFunc(tt.want, func(v CertificateVerdict) bool { return v != CertificatesFit })
			if !slices.Equal(got, tt.want) || (len(res.Approved) == 1) != fits {
				t.Errorf("verdicts %v, approved %v, want %v", got, res.Approved, tt.want)
			}
		})
	}
}

// The question about a service names every address, and a yes counts for exactly that set.
func TestAConsentCoversTheAddressesItNames(t *testing.T) {
	w, svc := mailWorld(t)
	certs := selfSignedPEM(t, "device")
	trusted := at(w.base, receiveAt, sendAt, certs)
	consent := CertificateConsentFor(w.v, w.base, trusted, "mail")
	if !consent.Ask || !strings.Contains(consent.Address, receiveAt) || !strings.Contains(consent.Address, sendAt) {
		t.Fatalf("consent = %+v, want both addresses named", consent)
	}
	elsewhere := at(w.base, receiveAt, "smtps://b.example.test:465", certs)
	if res := ApproveConsented(grantedProof(t), w.v, SnapshotApprovals(w.v, w.base), elsewhere, consent); len(res.Approved) != 0 {
		t.Errorf("approved %v at an address the question did not name", res.Approved)
	}
	alone := consent
	alone.Connections = nil
	svc.Agree(grantedProof(t), alone)
	if !svc.agreed.holds(serviceTrust(trusted, "mail")) || svc.agreed.holds(serviceTrust(elsewhere, "mail")) {
		t.Error("the yes of this process does not count for exactly the addresses it was given for")
	}
	if res := ApproveConsented(grantedProof(t), w.v, SnapshotApprovals(w.v, w.base), trusted, consent); !slices.Equal(res.Approved, []string{"work"}) {
		t.Errorf("approved %v, want the connection the yes was given for", res.Approved)
	}
	draft := ConnectionDraft{Provider: "testmail", Consent: consent, Addresses: map[string]string{"receive": receiveAt, "send": sendAt}}
	draft.Consent.pem = certs
	if draft.newService(w.base).CACertificates != certs {
		t.Error("a draft at the agreed addresses lost its certificate")
	}
	draft.Addresses = map[string]string{"receive": receiveAt, "send": "smtps://b.example.test:465"}
	if draft.newService(w.base).CACertificates != "" {
		t.Error("a draft at another address took the certificate over")
	}
}

// Each address is asked for its own certificate, and a yes for one keeps what the other needs.
func TestTrustServerAddressByAddress(t *testing.T) {
	one, onePEM := ownDevice(t, nil)
	two, twoPEM := ownDevice(t, nil)
	_, oldPEM := ownDevice(t, nil)
	_, svc := mailWorld(t)
	cfg, rev, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg = at(cfg, mailDevice(t, one, config.AddressIMAPS), mailDevice(t, two, config.AddressSMTPS), oldPEM)
	if _, err := svc.SaveConfig(grantedProof(t), cfg, cfg, rev); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ purpose, want string }{{"receive", onePEM}, {"send", onePEM + twoPEM}} {
		if cfg, rev, err = svc.Load(); err != nil {
			t.Fatal(err)
		}
		check := svc.CheckServerAddress(t.Context(), "work", nil, step.purpose)
		if check.Finding != provider.CertificateUnknown || check.Purpose != step.purpose {
			t.Fatalf("%s: check = %+v", step.purpose, check)
		}
		saved, err := svc.TrustServer(grantedProof(t), cfg, rev, check)
		if err != nil || saved.Config.Services["mail"].CACertificates != step.want {
			t.Fatalf("%s: TrustServer() = %v, certificates %q", step.purpose, err, saved.Config.Services["mail"].CACertificates)
		}
	}
	for _, purpose := range []string{"receive", "send"} {
		if again := svc.CheckServerAddress(t.Context(), "work", nil, purpose); again.Finding != provider.CertificateTrusted {
			t.Errorf("%s after both answers: %v, want it trusted", purpose, again.Finding)
		}
	}
	for _, purpose := range []string{"", "other"} {
		if none := svc.CheckServerAddress(t.Context(), "work", nil, purpose); none.Finding != provider.CertificateUnread || none.Consent().pem != "" {
			t.Errorf("%q: check = %+v, want nothing", purpose, none)
		}
	}
}

// A yes keeps no certificate the question did not show, unless a person agreed to it before: one put into the
// configuration by hand is dropped, also where the other server cannot be judged.
func TestAYesKeepsOnlyCertificatesAPersonAgreedTo(t *testing.T) {
	device, devicePEM := ownDevice(t, nil)
	_, agreedPEM := ownDevice(t, nil)
	_, strayPEM := ownDevice(t, nil)
	for name, tt := range map[string]struct{ approved, stored, want string }{
		"put in by hand":  {"", strayPEM, devicePEM},
		"agreed before":   {agreedPEM, agreedPEM, agreedPEM + devicePEM},
		"one of the two":  {agreedPEM, agreedPEM + strayPEM, agreedPEM + devicePEM},
		"agreed, removed": {agreedPEM, strayPEM, devicePEM},
	} {
		t.Run(name, func(t *testing.T) {
			w, plain := mailWorld(t)
			svc := ForVault(plain.store, w.v, connlog.SurfaceTUI, nil)
			// The server to send at is not in the own network, so it is never judged.
			receive, send := mailDevice(t, device, config.AddressIMAPS), "smtps://203.0.113.7:465"
			if _, err := approval.Approve(at(w.base, receive, send, tt.approved), w.v, []string{"work"}); err != nil {
				t.Fatal(err)
			}
			if err := svc.store.Save(at(w.base, receive, send, tt.stored)); err != nil {
				t.Fatal(err)
			}
			cfg, rev, err := svc.Load()
			if err != nil {
				t.Fatal(err)
			}
			saved, err := svc.TrustServer(grantedProof(t), cfg, rev, svc.CheckServerAddress(t.Context(), "work", nil, "receive"))
			if err != nil || saved.Config.Services["mail"].CACertificates != tt.want {
				t.Fatalf("TrustServer() = %v, certificates %q, want %q", err, saved.Config.Services["mail"].CACertificates, tt.want)
			}
		})
	}
}

// An export and an import carry every address, and an imported address approves nothing.
func TestAddressesSurviveExportAndImport(t *testing.T) {
	_, svc := mailWorld(t)
	file := filepath.Join(t.TempDir(), "export.yaml")
	if _, err := svc.ExportConfig(grantedProof(t), ExportSelection{All: true}, file); err != nil {
		t.Fatal(err)
	}
	store := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), mailCatalog{})
	target := New(store, newFakeSecrets(), connlog.SurfaceCLI, &redact.Redactor{}).WithVaultProcessSupport(false)
	plan, err := target.PlanImport(file, ImportModeCreate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.ApplyImport(grantedProof(t), plan); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil || !maps.Equal(loaded.Services["mail"].Addresses, map[string]string{"receive": receiveAt, "send": sendAt}) {
		t.Errorf("imported service = %+v, %v", loaded.Services["mail"], err)
	}
}

// The connection a draft's targets are read for has the addresses the saved one resolves to.
func TestADraftResolvesTheAddressesOfItsService(t *testing.T) {
	w, _ := mailWorld(t)
	saved, err := w.base.Resolve("work", "")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := draftResolved(w.base, ConnectionDraft{Provider: "testmail", Service: "mail", Credential: "key"})
	if err != nil || !reflect.DeepEqual(draft.Addresses, saved.Addresses) || len(draft.Addresses) != 2 {
		t.Errorf("draftResolved() = %+v, %v, want %+v", draft, err, saved.Addresses)
	}
}
