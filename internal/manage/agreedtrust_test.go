package manage

import (
	"context"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// yesTo is a yes to the question about certs at address.
func yesTo(address, certs string) CertificateConsent {
	return ServerCheck{Finding: provider.CertificateUnknown, trust: vault.Scope{Origin: address}, pem: certs}.Consent()
}

// A new connection is approved by its save where a person agreed in this process to exactly the certificates of
// its service at exactly its address. Nothing else is: not another connection, and not with a later answer.
func TestAYesApprovesTheNextConnection(t *testing.T) {
	const here, moved = "https://a.example.test", "https://moved.example.test"
	certs, other := selfSignedPEM(t, "device"), selfSignedPEM(t, "device")
	tests := map[string]struct {
		answers []CertificateConsent
		direct  string
		address string
		certs   string
		want    []string
	}{
		"as agreed":           {[]CertificateConsent{yesTo(here, certs)}, "fresh", here, certs, []string{"fresh"}},
		"not asked":           {nil, "fresh", here, certs, nil},
		"no question to ask":  {[]CertificateConsent{{}, ServerCheck{trust: vault.Scope{Origin: here}, pem: certs}.Consent()}, "fresh", here, certs, nil},
		"another certificate": {[]CertificateConsent{yesTo(here, certs)}, "fresh", here, other, nil},
		"one more":            {[]CertificateConsent{yesTo(here, certs)}, "fresh", here, certs + other, nil},
		"another address":     {[]CertificateConsent{yesTo(here, certs)}, "fresh", moved, certs, nil},
		"replaced since":      {[]CertificateConsent{yesTo(here, certs), yesTo(here, other)}, "fresh", here, certs, nil},
		"not saved by name":   {[]CertificateConsent{yesTo(here, certs)}, "", here, certs, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			w := newApprovalWorld(t)
			svc := ForVault(nil, w.v, connlog.SurfaceTUI, nil)
			for _, answer := range tt.answers {
				svc.Agree(grantedProof(t), answer)
			}
			after := trusting(w.base, "a", tt.address, tt.certs)
			after.Connections["fresh"] = config.Connection{Service: "s-a", Credential: "c-b",
				Effects: []config.Effect{config.EffectRead}}
			res := svc.ApproveSaved(grantedProof(t), w.v, SnapshotApprovals(w.v, w.base), after, tt.direct)
			if !reflect.DeepEqual(res.Approved, tt.want) {
				t.Errorf("approved %v, want %v", res.Approved, tt.want)
			}
		})
	}
}

// A yes lets the targets of a draft be read before its service has an approved connection, for exactly what it
// was given. Another certificate or address in the file is refused, a save that takes the certificate away ends
// it, and a second service, as another process has one, does not know it.
func TestAYesCountsForDraftsInThisProcessOnly(t *testing.T) {
	f := newBrowseFixture(t, draftVault(t))
	f.readSecret = true
	f.list = func(config.TargetListRequest) (config.TargetPage, error) { return config.TargetPage{}, nil }
	const here = "https://wiki.example.test"
	certs, other := selfSignedPEM(t, "device"), selfSignedPEM(t, "other")
	write := func(address, certs string, own bool) {
		t.Helper()
		before, rev, err := f.svc.Load()
		if err != nil {
			t.Fatal(err)
		}
		after := before.Clone()
		after.Services["wiki-svc"] = config.Service{Provider: "wiki", BaseURL: address, CACertificates: certs}
		if own {
			_, err = f.svc.SaveConfig(grantedProof(t), before, after, rev)
		} else {
			err = f.svc.store.SaveIfUnchanged(after, rev)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(svc *Service) string {
		f.seen, f.calls = "", 0
		_, _, err := svc.ListDraftTargets(context.Background(), grantedProof(t), vaultDraft(), config.TargetListRequest{Kind: "space"})
		if (err == nil) != (f.seen != "") {
			t.Errorf("err %v, secret read %v", err, f.seen != "")
		}
		return choiceCode(err)
	}
	const refused = "certificates-unconfirmed"
	write(here, certs, true)
	if got := read(f.svc); got != refused {
		t.Errorf("before the yes: %q", got)
	}
	f.svc.Agree(grantedProof(t), yesTo(here, certs))
	second := New(f.svc.store, f.svc.secrets, connlog.SurfaceTUI, nil).WithVaultProcessSupport(false).WithTargetSource(f.svc.targets)
	if own, another := read(f.svc), read(second); own != "" || another != refused {
		t.Errorf("after the yes: %q here, %q in another process", own, another)
	}
	for what, change := range map[string][2]string{"another certificate": {here, other}, "one more": {here, certs + other},
		"another address": {"https://moved.example.test", certs}} {
		write(change[0], change[1], false)
		if got := read(f.svc); got != refused {
			t.Errorf("%s in the file: %q", what, got)
		}
	}
	write(here, certs, false)
	if got := read(f.svc); got != "" {
		t.Errorf("the agreed one back in the file: %q", got)
	}
	write(here, "", true)
	write(here, certs, false)
	if got := read(f.svc); got != refused {
		t.Errorf("after it was taken away here: %q", got)
	}
}

// Once an approval holds the certificates, the yes is over: after the approval is gone, the next connection is
// asked for again.
func TestAYesEndsWithTheApprovalItLedTo(t *testing.T) {
	const here = "https://a.example.test"
	certs := selfSignedPEM(t, "device")
	w := newApprovalWorld(t)
	svc := ForVault(nil, w.v, connlog.SurfaceTUI, nil)
	base := trusting(w.base, "a", here, certs)
	delete(base.Connections, "a")
	with := func(name string) *config.Config {
		cfg := base.Clone()
		cfg.Connections[name] = config.Connection{Service: "s-a", Credential: "c-b", Effects: []config.Effect{config.EffectRead}}
		return cfg
	}
	save := func(name string) []string {
		return svc.ApproveSaved(grantedProof(t), w.v, SnapshotApprovals(w.v, base), with(name), name).Approved
	}
	svc.Agree(grantedProof(t), yesTo(here, certs))
	if got := save("first"); !reflect.DeepEqual(got, []string{"first"}) {
		t.Fatalf("approved %v, want first", got)
	}
	if got := save("second"); len(got) != 0 {
		t.Errorf("approved %v after first is gone", got)
	}

	// A yes that approves a connection itself leaves nothing behind either.
	consent := yesTo(here, certs)
	consent.Connections = []string{"a"}
	svc.Agree(grantedProof(t), yesTo(here, certs))
	svc.Agree(grantedProof(t), consent)
	if got := save("third"); len(got) != 0 {
		t.Errorf("approved %v after a yes that named its connections", got)
	}
}
