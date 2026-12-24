package tui

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// mailCatalog adds a provider with an address to receive and one to send to the providers of the tests; only
// leaves it as the only provider.
type mailCatalog struct {
	config.ProviderCatalog
	only bool
}

func (c mailCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	if id != "testmail" {
		return c.ProviderCatalog.ProviderMetadata(id)
	}
	address := func(purpose, label, labelDE string, forms ...config.AddressForm) config.AddressMetadata {
		a := config.AddressMetadata{Purpose: purpose, Label: label, LabelDE: labelDE,
			Help: "the server your provider names", HelpDE: "der Server, den dein Anbieter nennt"}
		for _, form := range forms {
			a.Forms = append(a.Forms, config.AddressFormMetadata{Form: form})
		}
		return a
	}
	return config.ProviderMetadata{ID: "testmail", Name: "Test mail", NoBaseURL: true,
		DefaultEffects: []config.Effect{config.EffectRead}, SupportedEffects: []config.Effect{config.EffectRead},
		SecretRoles: []config.SecretRole{{Name: "token"}}, Addresses: []config.AddressMetadata{
			address("receive", "Server to receive", "Server zum Empfangen", config.AddressIMAPS, config.AddressIMAPStartTLS),
			address("send", "Server to send", "Server zum Senden", config.AddressSMTPS, config.AddressSMTPStartTLS)}}, true
}

func (c mailCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	mail, _ := c.ProviderMetadata("testmail")
	if c.only {
		return []config.ProviderMetadata{mail}
	}
	return append(c.ProviderCatalog.ProviderMetadataAll(), mail)
}

// The detail screen shows every address of the service with its purpose: a changed one as before and after, a
// new connection's as they are, and one that is no address masked. None passes for unchanged.
func TestApprovalDetailShowsEveryAddress(t *testing.T) {
	receive := vault.ServiceAddress{Purpose: "receive", Address: "imaps://a.example.test:993"}
	before := vault.Scope{Connection: "work", Credential: "key", Provider: "testmail",
		Addresses: []vault.ServiceAddress{receive, {Purpose: "old", Address: "smtps://a.example.test:465"}}}
	after := before
	after.Addresses = []vault.ServiceAddress{receive, {Purpose: "send", Address: "marker-value"}}
	after.CACertificates = []string{"aa11"}
	shown := func(c approval.Change) string { return strings.Join(approvalDetailRows(c), "\n") }

	changed := shown(approval.Change{Before: &before, After: after, UnconfirmedCertificates: true, Fields: []approval.FieldChange{
		{Field: "address old", Purpose: "old", Before: "smtps://a.example.test:465", After: "(none)"},
		{Field: "address send", Purpose: "send", Before: "(none)", After: "***"}}})
	fresh := shown(approval.Change{New: true, After: after})
	for _, want := range []string{"address old", "smtps://a.example.test:465", "address send", "address receive"} {
		if !strings.Contains(changed, want) {
			t.Errorf("changed connection lacks %q:\n%s", want, changed)
		}
	}
	for _, want := range []string{"address receive imaps://a.example.test:993", "address send ***",
		"receive imaps://a.example.test:993, send ***"} {
		if !strings.Contains(fresh, want) {
			t.Errorf("new connection lacks %q:\n%s", want, fresh)
		}
	}
	if strings.Contains(changed+fresh, "marker-value") || strings.Contains(fresh, "origin") {
		t.Errorf("shown a value that is no address, or an endpoint the service does not have:\n%s\n%s", changed, fresh)
	}
}

// Saving the service form unchanged keeps the addresses, with the port written out; the raw view shows them.
func TestServiceFormKeepsTheAddresses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := config.NewStore(path, mailCatalog{ProviderCatalog: testCatalog(t)})
	cfg := store.New()
	addresses := map[string]string{"receive": "imaps://a.example.test", "send": "smtps://a.example.test"}
	cfg.Services["mail"] = config.Service{Provider: "testmail", Addresses: addresses}
	mustNoError(t, store.Save(cfg))
	secrets, _ := newResolver(t, filepath.Dir(path), nil)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	openEntryForm(t, m, sectionServices, "mail")

	saved := m.cfg.Clone()
	mustNoError(t, m.apply(saved, "mail"))
	want := map[string]string{"receive": "imaps://a.example.test:993", "send": "smtps://a.example.test:465"}
	if !maps.Equal(saved.Services["mail"].Addresses, want) || saved.Validate() != nil {
		t.Errorf("saved service = %+v, %v, want its addresses kept", saved.Services["mail"], saved.Validate())
	}
	if raw := m.rawLines("mail"); !slices.ContainsFunc(raw, func(l string) bool { return strings.Contains(l, "smtps://a.example.test") }) {
		t.Errorf("raw view = %q, want the addresses", raw)
	}
	m.cfg.Services["mail"].Addresses["send"] = "smtps://user:marker-value" + "@a.example.test"
	if raw := strings.Join(m.rawLines("mail"), "\n"); strings.Contains(raw, "marker-value") ||
		m.cfg.Services["mail"].Addresses["send"] == config.SecretMask {
		t.Errorf("raw view = %q, want the credentials masked in the view alone", raw)
	}
}
