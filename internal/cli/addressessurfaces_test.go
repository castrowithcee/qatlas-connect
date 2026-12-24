package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// relayRegistry holds a provider with an address to receive and one to send, beside one with neither.
func relayRegistry(t *testing.T) *capability.Registry {
	t.Helper()
	address := func(purpose string, form config.AddressForm) config.AddressMetadata {
		return config.AddressMetadata{Purpose: purpose, Label: "Server to " + purpose, LabelDE: "Server", Help: "help",
			HelpDE: "Hilfe", Forms: []config.AddressFormMetadata{{Form: form}}}
	}
	reg := capability.NewRegistry()
	for _, metadata := range []config.ProviderMetadata{
		{ID: "relay", Name: "Relay", Description: "Test relay", NoBaseURL: true,
			Addresses:   []config.AddressMetadata{address("receive", config.AddressIMAPS), address("send", config.AddressSMTPS)},
			SecretRoles: []config.SecretRole{{Name: "token"}}},
		{ID: "plain", Name: "Plain", Description: "Test system", SecretRoles: []config.SecretRole{{Name: "token"}}},
	} {
		if err := reg.RegisterProvider(metadata, nil); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func relayFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConfigValidateNamesEveryAddressProblem(t *testing.T) {
	path := relayFile(t, `version: 1
services:
  first:
    provider: relay
    addresses:
      receive: https://a.example.test
      other: imaps://a.example.test:993
  second:
    provider: plain
    base_url: https://a.example.test
    addresses:
      receive: imaps://a.example.test:993
`)
	opts := &Options{}
	var out, errOut bytes.Buffer
	run(newRootCommand(opts, relayRegistry(t)), opts, []string{"config", "validate", "--config", path},
		&out, &errOut)
	got := out.String() + errOut.String()
	for _, want := range []string{"services.first.addresses.receive: does not use an accepted form",
		"services.first.addresses.send: is required", "services.first.addresses: hold an address",
		"services.second.addresses: must be absent"} {
		if !strings.Contains(got, want) {
			t.Errorf("validate lacks %q:\n%s", want, got)
		}
	}
}

const relayConfig = `version: 1
services:
  mail:
    provider: relay
    addresses:
      receive: imaps://a.example.test:993
      send: smtps://a.example.test:465
`

func TestImportPreviewAndOverviewNameEveryAddress(t *testing.T) {
	const named = "receive imaps://a.example.test:993, send smtps://a.example.test:465"
	reg := relayRegistry(t)
	red := &redact.Redactor{}
	store := config.NewStore(relayFile(t, "version: 1\n"), reg)
	svc := manage.New(store, nil, connlog.SurfaceCLI, red)
	plan, err := svc.PlanImport(relayFile(t, "format: qatlas-config-export\nformat_version: 1\n"+strings.TrimPrefix(relayConfig, "version: 1\n")),
		manage.ImportModeCreate)
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{Redactor: red}
	var text bytes.Buffer
	writeImportPlan(&text, opts, plan, "", false)
	if !strings.Contains(text.String(), "address "+named) {
		t.Errorf("preview:\n%s", text.String())
	}
	doc, err := json.Marshal(importDocumentOf(opts, plan, true))
	if err != nil || !strings.Contains(string(doc), `"address":"`+named+`"`) {
		t.Errorf("document = %s, %v", doc, err)
	}

	cfg, err := config.NewStore(relayFile(t, relayConfig), reg).Load()
	if err != nil {
		t.Fatal(err)
	}
	rows := buildOverview(reg, cfg).Services
	if len(rows) != 1 || !strings.Contains(rows[0].BaseURL, "Server to receive: a.example.test:993") ||
		!strings.Contains(rows[0].BaseURL, "Server to send: a.example.test:465") {
		t.Errorf("overview rows = %+v", rows)
	}
}
