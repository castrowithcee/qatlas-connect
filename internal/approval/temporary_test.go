package approval

import (
	"reflect"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// temporaryFixture approves the connection "cloud", which offers one tool for good and those of a prefix until
// soonText, and returns the catalog, to register a further tool in it.
func temporaryFixture(t *testing.T) (*config.Config, *vault.Vault, renameCatalog) {
	t.Helper()
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	catalog := renameCatalog{"acme.cloud": {ID: "acme.cloud", SupportedEffects: config.Effects(), Tools: []config.ToolMetadata{
		{ID: "acme.cloud.dns.zones.get", Effect: config.EffectRead},
		{ID: "acme.cloud.iam.users.get", Effect: config.EffectRead}}}}
	cfg := config.New(catalog)
	cfg.Services["cloud"] = config.Service{Provider: "acme.cloud", BaseURL: "https://cloud.example.test"}
	cfg.Credentials["key"] = config.Credential{Type: config.CredentialTypeVault}
	cfg.Connections["cloud"] = config.Connection{Service: "cloud", Credential: "key", Tools: []string{"acme.cloud.dns.zones.get"},
		TemporaryTools: []config.TemporaryTool{{Tool: "acme.cloud.iam.*", Until: soonText}}}
	v := vault.New(t.TempDir())
	if err := v.Set("key", "token", "synthetic-token", func(string) (string, error) { return passphrase, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(cfg, v, nil); err != nil {
		t.Fatal(err)
	}
	return cfg, v, catalog
}

func setTemporary(cfg *config.Config, entries ...config.TemporaryTool) {
	conn := cfg.Connections["cloud"]
	conn.TemporaryTools = entries
	cfg.Connections["cloud"] = conn
}

// Every change of the temporary tools alone opens the connection and is shown with tool, effects and end. Only
// dropping one is approved by a save, since no form shows the rest.
func TestAChangeOfTemporaryToolsIsShown(t *testing.T) {
	const approved = "acme.cloud.iam.* (read) until 2030-01-02 12:00:00 UTC"
	for name, tc := range map[string]struct {
		entries        []config.TemporaryTool
		after          string
		added, removed []string
		direct         bool
	}{
		"add": {[]config.TemporaryTool{{Tool: "acme.cloud.iam.*", Until: soonText}, {Tool: "acme.cloud.iam.users.get", Until: laterText}},
			approved + "; acme.cloud.iam.users.get (read) until 2030-01-02 18:00:00 UTC",
			[]string{"acme.cloud.iam.users.get (read) until 2030-01-02 18:00:00 UTC"}, nil, false},
		"lengthen": {[]config.TemporaryTool{{Tool: "acme.cloud.iam.*", Until: laterText}},
			"acme.cloud.iam.* (read) until 2030-01-02 18:00:00 UTC",
			[]string{"acme.cloud.iam.* (read) until 2030-01-02 18:00:00 UTC"}, []string{approved}, false},
		"unreadable": {[]config.TemporaryTool{{Tool: "acme.cloud.iam.*", Until: "soon"}},
			`acme.cloud.iam.* (read) until "soon", which is no time, so it offers nothing`,
			[]string{`acme.cloud.iam.* (read) until "soon", which is no time, so it offers nothing`}, []string{approved}, false},
		"drop": {nil, "(none)", nil, []string{approved}, true},
	} {
		cfg, v, _ := temporaryFixture(t)
		setTemporary(cfg, tc.entries...)
		report, err := Pending(cfg, v)
		if err != nil || len(report.Open) != 1 {
			t.Fatalf("%s: Pending() = %+v, %v, want the connection open", name, report, err)
		}
		change := report.Open[0]
		f := fieldOf(t, change.Fields, FieldTemporaryTools)
		if len(change.Fields) != 1 || f.Before != approved || f.After != tc.after ||
			!reflect.DeepEqual(f.Added, tc.added) || !reflect.DeepEqual(f.Removed, tc.removed) {
			t.Errorf("%s: fields = %+v", name, change.Fields)
		}
		if got := ListItems(FieldTemporaryTools, &change.After); !reflect.DeepEqual(got, TemporaryItems(change.After.TemporaryTools)) {
			t.Errorf("%s: ListItems() = %q", name, got)
		}
		if got := DirectApprovable(change); got != tc.direct {
			t.Errorf("%s: DirectApprovable() = %v, want %v", name, got, tc.direct)
		}
		change.New, change.Fields = true, nil
		if got := DirectApprovable(change); got != tc.direct {
			t.Errorf("%s, as a new connection: DirectApprovable() = %v, want %v", name, got, tc.direct)
		}
	}
}

// A prefix that comes to cover an effect nobody approved needs a new approval, as in a tools list.
func TestATemporaryPrefixGrowthOfAnEffectNeedsANewApproval(t *testing.T) {
	cfg, v, catalog := temporaryFixture(t)
	register := func(tool config.ToolMetadata) Report {
		metadata := catalog["acme.cloud"]
		metadata.Tools = append(append([]config.ToolMetadata(nil), metadata.Tools...), tool)
		catalog["acme.cloud"] = metadata
		report, err := Pending(cfg, v)
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	if report := register(config.ToolMetadata{ID: "acme.cloud.iam.users.list", Effect: config.EffectRead}); len(report.Open) != 0 {
		t.Errorf("a further tool of an approved effect opened %v", openNames(report))
	}
	report := register(config.ToolMetadata{ID: "acme.cloud.iam.users.delete", Effect: config.EffectDelete})
	if len(report.Open) != 1 || len(report.Open[0].Fields) != 1 || report.Open[0].Fields[0].Field != FieldTemporaryTools {
		t.Errorf("a tool of a new effect left %+v, want the temporary tools open", report.Open)
	}
}
