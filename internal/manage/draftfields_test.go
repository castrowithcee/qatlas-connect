package manage

import (
	"encoding/pem"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// fieldCatalog knows one provider that fills every part of a resolved connection.
type fieldCatalog struct{}

func (fieldCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	all := fieldCatalog{}.ProviderMetadataAll()
	return all[0], id == all[0].ID
}

func (fieldCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	return []config.ProviderMetadata{{ID: "full", Name: "Full", DefaultBaseURL: "https://full.example.test",
		Addresses: []config.AddressMetadata{{Purpose: "send",
			Forms: []config.AddressFormMetadata{{Form: config.AddressSMTPS}}}},
		SecretRoles: []config.SecretRole{{Name: "client_id", Identifier: true}, {Name: "token"}},
		Token:       &config.TokenMetadata{Scopes: map[string][]string{"full.page.get": {"read"}}},
		Tools:       []config.ToolMetadata{{ID: "full.page.get", Effect: config.EffectRead}}}}
}

// fullConfig holds the connection "saved", which sets everything a connection, its service and its credential
// can set. With outdated, its targets are held back as those of an old schema.
func fullConfig(t *testing.T, outdated bool) *config.Config {
	t.Helper()
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))

	cfg := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), fieldCatalog{}).New()
	cfg.Services["svc"] = config.Service{Provider: "full", BaseURL: "https://own.example.test",
		Addresses: map[string]string{"send": "smtps://a.example.test:465"}, Options: map[string]string{"o": "1"},
		CACertificates: ca}
	cfg.Credentials["key"] = config.Credential{Type: config.CredentialTypeVault, Provider: "full"}
	cfg.Credentials["payload"] = config.Credential{Type: config.CredentialTypeVault, Forward: true,
		Fields: []string{"f"}}
	cfg.Connections["saved"] = config.Connection{ID: "id-1", Service: "svc", Credential: "key",
		Target: "a", Targets: []string{"a", "b"}, Exclude: []string{"c"}, TargetsOutdated: outdated,
		Tools: []string{"full.page.get"}, Paths: []string{"~/p"},
		Files: config.Files{Read: []string{"~/r"}, Write: []string{"~/w"}}, ForwardSecrets: []string{"payload"},
		TemporaryTools: []config.TemporaryTool{{Tool: "full.page.get", Until: "2030-01-02T03:04:05Z"}},
		Disabled:       true, ActiveUntil: "2030-01-02T03:04:05Z", ServiceAccount: "sa@example.test"}
	return cfg
}

// A draft is read from the same service as the saved connection, so it carries every field the saved one does
// but those listed here, and a new field of Resolved fails this test until it is filled or listed.
func TestADraftResolvesFieldByFieldAsTheSavedConnection(t *testing.T) {
	// The fields a draft leaves empty, and why.
	empty := map[string]string{
		"Name": "a draft is not saved", "ID": "a draft is not saved",
		"Exclude": "a draft chooses targets only", "Effects": "a draft releases nothing", "Tools": "as Effects",
		"TemporaryTools": "as Effects", "RunningTools": "as Effects",
		"Paths": "as Effects", "Files": "as Effects", "ForwardSecrets": "as Effects", "Forward": "as Effects",
		"TokenScopes": "as Effects", "Disabled": "a draft is being set up", "ActiveUntil": "as Disabled",
		"ServiceAccount":  "the draft has none",
		"Identifiers":     "a draft masks every role",
		"SecretRoles":     "a draft never skips the vault for variables alone",
		"TargetsOutdated": "a draft has no former targets", "FormerTarget": "as TargetsOutdated",
		"FormerTargets": "as TargetsOutdated", "FormerExclude": "as TargetsOutdated",
	}

	cfg := fullConfig(t, false)
	saved, err := cfg.ResolveForApproval("saved", "")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ApplyRunningTools(saved, time.Time{})
	outdated, err := fullConfig(t, true).ResolveForApproval("saved", "")
	if err != nil {
		t.Fatal(err)
	}
	// The draft's configuration is validated whole, so it holds only the service and the credential.
	delete(cfg.Connections, "saved")
	draft, err := draftResolved(cfg, ConnectionDraft{Provider: "full", Service: "svc", Credential: "key",
		Targets: []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}

	fields := reflect.TypeOf(config.Resolved{})
	for i := range fields.NumField() {
		name := fields.Field(i).Name
		full, held := reflect.ValueOf(*saved).Field(i), reflect.ValueOf(*outdated).Field(i)
		if full.IsZero() && held.IsZero() {
			t.Errorf("%s is empty in the fully set connection; extend fullConfig", name)
		}
		got := reflect.ValueOf(*draft).Field(i)
		switch _, listed := empty[name]; {
		case listed:
			if !got.IsZero() {
				t.Errorf("draft %s = %v, want empty: it is listed so", name, got)
			}
		// The saved connection's one target field and its list are stored apart from the draft's list.
		case name == "Target":
		case name == "CACertificates":
			if got.String() == "" {
				t.Errorf("draft CACertificates is empty")
			}
		case !reflect.DeepEqual(got.Interface(), full.Interface()):
			t.Errorf("draft %s = %v, want %v", name, got, full)
		}
	}
}
