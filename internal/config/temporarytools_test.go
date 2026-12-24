package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	yaml "go.yaml.in/yaml/v3"
)

var temporaryEnd = clockNow.Add(time.Hour)

// temporaryCatalog is prefixCatalog with a tool that writes local files, targets that keep the storage tools out
// of reach, a renamed and a removed tool, and token scopes.
func temporaryCatalog() testProviderCatalog {
	catalog := prefixCatalog()
	cloud := catalog["acme.cloud"]
	cloud.Tools = append(cloud.Tools, ToolMetadata{ID: "acme.cloud.iam.report.get", Effect: EffectRead, LocalFiles: LocalFilesWrite})
	cloud.Target.Reaches = func(tool string, targets []string) (bool, []string) {
		return len(targets) == 0 || !strings.HasPrefix(tool, "acme.cloud.storage."), nil
	}
	cloud.RenamedTools = map[string]string{"acme.cloud.iam.users.show": "acme.cloud.iam.users.get"}
	cloud.RemovedTools = []string{"acme.cloud.iam.gone"}
	cloud.Token = &TokenMetadata{Scopes: map[string][]string{
		"acme.cloud.iam.users.create": {"users.write"}, "acme.cloud.iamx.things.get": {"things.read"}}}
	catalog["acme.cloud"] = cloud
	return catalog
}

// temporaryConfig holds the connection "cloud" that change edits.
func temporaryConfig(t *testing.T, change func(*Connection)) *Config {
	t.Helper()
	cfg := prefixConfig(t, temporaryCatalog(), nil)
	cfg.Credentials["key"] = Credential{Type: CredentialTypeVault, Provider: "acme.cloud"}
	conn := cfg.Connections["cloud"]
	change(&conn)
	cfg.Connections["cloud"] = conn
	return cfg
}

func untilEnd(tools ...string) []TemporaryTool {
	var out []TemporaryTool
	for _, tool := range tools {
		out = append(out, TemporaryTool{Tool: tool, Until: FormatActiveUntil(temporaryEnd)})
	}
	return out
}

// selections are the two ways a connection selects its tools; both offer acme.cloud.iamx.things.get for good.
var selections = map[string]func(*Connection){
	"effects": func(c *Connection) { c.Effects = []Effect{EffectRead} },
	"tools":   func(c *Connection) { c.Tools = []string{"acme.cloud.iamx.things.get"} },
}

// A temporary tool is offered until its end and is then refused as it would be without the entry; what the
// connection selects stays as it is throughout.
func TestATemporaryToolIsOfferedUntilItsEnd(t *testing.T) {
	const get, create = "acme.cloud.iam.users.get", "acme.cloud.iam.users.create"
	const sensitive = "acme.cloud.iam.policies.update"
	for mode, choose := range selections {
		plain := temporaryConfig(t, choose)
		for name, tc := range map[string]struct {
			entries []string
			offers  map[string]bool
		}{
			"exact":     {[]string{create}, map[string]bool{create: true, sensitive: false}},
			"prefix":    {[]string{"acme.cloud.iam.*"}, map[string]bool{get: true, create: true, sensitive: false}},
			"sensitive": {[]string{sensitive}, map[string]bool{create: false, sensitive: true}},
		} {
			cfg := temporaryConfig(t, func(c *Connection) { choose(c); c.TemporaryTools = untilEnd(tc.entries...) })
			if err := cfg.Validate(); err != nil {
				t.Fatalf("%s %s: Validate() = %v", mode, name, err)
			}
			for _, tool := range temporaryCatalog()["acme.cloud"].Tools {
				without := plain.ConnectionRefusal("cloud", tool, clockNow)
				want := without
				if tc.offers[tool.ID] {
					want = ""
				}
				if got := cfg.ConnectionRefusal("cloud", tool, temporaryEnd.Add(-time.Second)); tc.offers[tool.ID] && got != want {
					t.Errorf("%s %s: %s before the end = %q, want offered", mode, name, tool.ID, got)
				} else if offers, named := tc.offers[tool.ID]; named && !offers && got != without {
					t.Errorf("%s %s: %s before the end = %q, want %q", mode, name, tool.ID, got, without)
				}
				if got := cfg.ConnectionRefusal("cloud", tool, temporaryEnd); got != without {
					t.Errorf("%s %s: %s from the end on = %q, want %q", mode, name, tool.ID, got, without)
				}
			}
		}
	}
}

// Everything else that bounds a connection bounds its temporary tools too.
func TestTheConnectionStillBoundsItsTemporaryTools(t *testing.T) {
	storage := toolOf(t, temporaryCatalog(), "acme.cloud.storage.buckets.get")
	report := toolOf(t, temporaryCatalog(), "acme.cloud.iam.report.get")
	for name, tc := range map[string]struct {
		tool   ToolMetadata
		change func(*Connection)
		want   Refusal
	}{
		"targets":      {storage, func(c *Connection) { c.Target = "one" }, RefusalOutsideTargets},
		"no files":     {report, func(*Connection) {}, RefusalNoLocalFiles},
		"files":        {report, func(c *Connection) { c.Files.Write = []string{"/srv/out"} }, ""},
		"disabled":     {storage, func(c *Connection) { c.Disabled = true }, RefusalDisabled},
		"active until": {storage, func(c *Connection) { c.ActiveUntil = FormatActiveUntil(clockNow) }, RefusalDisabled},
		"outdated":     {storage, func(c *Connection) { c.TargetsOutdated = true }, RefusalTargetsOutdated},
		"blocked":      {storage, func(c *Connection) { c.BlockedTools = []string{storage.ID} }, ""},
	} {
		cfg := temporaryConfig(t, func(c *Connection) {
			c.Tools, c.TemporaryTools = []string{}, untilEnd(tc.tool.ID)
			tc.change(c)
		})
		if got := cfg.ConnectionRefusal("cloud", tc.tool, clockNow); got != tc.want {
			t.Errorf("%s: refusal = %q, want %q", name, got, tc.want)
		}
	}
	// A block keeps a tool from being requested; it outlives the temporary offer.
	cfg := temporaryConfig(t, func(c *Connection) {
		c.Tools, c.TemporaryTools, c.BlockedTools = []string{}, untilEnd(storage.ID), []string{storage.ID}
	})
	if changed := cfg.ReleaseCoveredBlocks(); len(changed) != 0 || !cfg.BlocksTool("cloud", storage.ID) || cfg.Validate() != nil {
		t.Errorf("released %v, Validate() = %v, want the block kept and valid", changed, cfg.Validate())
	}
}

func TestTemporaryToolsAreValidatedLikeAToolsList(t *testing.T) {
	for name, tc := range map[string]struct {
		entries []TemporaryTool
		code    string
	}{
		"valid":            {untilEnd("acme.cloud.iam.*", "acme.cloud.iam.policies.update"), ""},
		"past":             {[]TemporaryTool{{"acme.cloud.iam.users.get", "2001-02-03"}}, ""},
		"removed":          {untilEnd("acme.cloud.iam.gone"), ""},
		"no end":           {[]TemporaryTool{{Tool: "acme.cloud.iam.users.get"}}, CodeInvalidTemporaryEnd},
		"unreadable end":   {[]TemporaryTool{{"acme.cloud.iam.users.get", "tomorrow"}}, CodeInvalidTemporaryEnd},
		"unknown":          {untilEnd("acme.cloud.iam.nothing"), CodeUnknownToolEntry},
		"no tool":          {untilEnd(""), CodeUnknownToolEntry},
		"whole provider":   {untilEnd("acme.cloud.*"), CodeInvalidToolPrefix},
		"sensitive prefix": {untilEnd("acme.cloud.guarded.*"), CodeToolPrefixNoMatch},
		"other provider":   {untilEnd("other.pages.get"), CodeToolOfOtherProvider},
		"twice":            {untilEnd("acme.cloud.iam.*", "acme.cloud.iam.*"), CodeDuplicateTool},
	} {
		err := temporaryConfig(t, func(c *Connection) { c.TemporaryTools = tc.entries }).Validate()
		problems := Problems(err)
		if tc.code == "" {
			if err != nil {
				t.Errorf("%s: Validate() = %v", name, err)
			}
			continue
		}
		if len(problems) != 1 || problems[0].Code != tc.code || problems[0].Field != "temporary_tools" || problems[0].Hint() == "" {
			t.Errorf("%s: Validate() = %v, want one %s of temporary_tools with a hint", name, err, tc.code)
		}
	}
	cfg := temporaryConfig(t, func(c *Connection) { c.TemporaryTools = untilEnd("acme.cloud.iam.gone") })
	if got := cfg.ToolWarnings(); len(got) != 1 || !strings.Contains(got[0], "connections.cloud.temporary_tools") {
		t.Errorf("ToolWarnings() = %q, want the removed tool named", got)
	}
}

const temporaryFile = `version: 4
services: {cloud: {provider: acme.cloud, base_url: "https://cloud.example.invalid"}}
credentials: {key: {type: vault, provider: acme.cloud}}
connections:
  cloud:
    service: cloud
    credential: key
    tools: [acme.cloud.iamx.things.get]
    temporary_tools:
      - {tool: acme.cloud.iam.users.show, until: 2001-02-03T04:05:06+02:00}
      - {tool: acme.cloud.iam.users.create, until: END}
`

// An end that does not read loads, offers nothing, and locks neither the connection nor another entry; ends are
// written canonical, a renamed tool under its current ID, and a file without the field stays without it.
func TestTemporaryToolsLoadAndAreWrittenCanonical(t *testing.T) {
	cfg, err := Decode(strings.NewReader(strings.Replace(temporaryFile, "END", "soon", 1)), temporaryCatalog())
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err == nil || cfg.Faulty("cloud") {
		t.Errorf("Validate() = %v, faulty %v, want a problem that does not lock", err, cfg.Faulty("cloud"))
	}
	catalog := temporaryCatalog()
	if cfg.ConnectionRefusal("cloud", toolOf(t, catalog, "acme.cloud.iam.users.create"), clockNow) != RefusalToolsList ||
		cfg.ConnectionRefusal("cloud", toolOf(t, catalog, "acme.cloud.iamx.things.get"), clockNow) != "" {
		t.Error("an end that does not read changes more than its own entry")
	}

	cfg, err = Decode(strings.NewReader(strings.Replace(temporaryFile, "END", "2030-01-02T12:00:00+02:00", 1)), catalog)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := yaml.Marshal(cfg.Clone())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tool: acme.cloud.iam.users.get\n", "2001-02-03T02:05:06Z", "2030-01-02T10:00:00Z"} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("written without %q:\n%s", want, encoded)
		}
	}
	if _, err := Decode(strings.NewReader(string(encoded)), catalog); err != nil {
		t.Errorf("the written file does not load: %v", err)
	}
	encoded, _ = yaml.Marshal(temporaryConfig(t, selections["tools"]))
	if strings.Contains(string(encoded), "temporary_tools") {
		t.Errorf("a connection without temporary tools wrote the field:\n%s", encoded)
	}
}

func TestWithoutExpiredToolsKeepsOnlyWhatRuns(t *testing.T) {
	entries := append(untilEnd("acme.cloud.iam.*"), TemporaryTool{"acme.cloud.iam.users.get", "2001-02-03"},
		TemporaryTool{"acme.cloud.iam.users.create", "soon"})
	conn := Connection{TemporaryTools: entries}
	if got := conn.WithoutExpiredTools(clockNow).TemporaryTools; !slices.Equal(got, entries[:1]) {
		t.Errorf("before the end = %v, want the one that runs", got)
	}
	if got := conn.WithoutExpiredTools(temporaryEnd).TemporaryTools; got != nil || len(conn.TemporaryTools) != 3 {
		t.Errorf("from the end on = %v, of %v, want none and the connection unchanged", got, conn.TemporaryTools)
	}
}

// Resolving carries every entry for the approval, in one order and form; what runs, and the token scopes for it,
// is added at the time of the call.
func TestResolvedCarriesTemporaryTools(t *testing.T) {
	cfg := temporaryConfig(t, func(c *Connection) {
		selections["tools"](c)
		c.TemporaryTools = []TemporaryTool{{"acme.cloud.iam.users.create", "2030-01-02T12:00:00+02:00"}, {"acme.cloud.iam.*", "2001-02-03T00:00:00Z"}}
	})
	resolved, err := cfg.ResolveForApproval("cloud", "")
	if err != nil {
		t.Fatal(err)
	}
	got := resolved.TemporaryTools
	if len(got) != 2 || got[0].Tool != "acme.cloud.iam.*" || !slices.Equal(got[0].Effects, []Effect{EffectRead, EffectCreate}) ||
		got[1].TemporaryTool != (TemporaryTool{"acme.cloud.iam.users.create", "2030-01-02T10:00:00Z"}) ||
		!slices.Equal(got[1].Effects, []Effect{EffectCreate}) {
		t.Errorf("TemporaryTools = %+v", got)
	}
	if !slices.Equal(resolved.Effects, []Effect{EffectRead}) || !slices.Equal(resolved.TokenScopes, []string{"things.read"}) {
		t.Errorf("effects %v, scopes %v, want those of the tools list alone", resolved.Effects, resolved.TokenScopes)
	}
	cfg.ApplyRunningTools(resolved, clockNow)
	if !slices.Equal(resolved.ListedTools(), []string{"acme.cloud.iamx.things.get", "acme.cloud.iam.users.create"}) ||
		!slices.Equal(resolved.TokenScopes, []string{"things.read", "users.write"}) {
		t.Errorf("before the end: listed %v, scopes %v", resolved.ListedTools(), resolved.TokenScopes)
	}
	cfg.ApplyRunningTools(resolved, temporaryEnd)
	if !slices.Equal(resolved.ListedTools(), resolved.Tools) || !slices.Equal(resolved.TokenScopes, []string{"things.read"}) {
		t.Errorf("from the end on: listed %v, scopes %v", resolved.ListedTools(), resolved.TokenScopes)
	}
}

func TestAConnectionIsNotIdleWhileATemporaryToolRuns(t *testing.T) {
	cfg := temporaryConfig(t, func(c *Connection) { c.Effects, c.TemporaryTools = []Effect{}, untilEnd("acme.cloud.storage.*") })
	if got := cfg.IdleWarning("cloud", clockNow); got != "" {
		t.Errorf("before the end: %s", got)
	}
	if got := cfg.IdleWarning("cloud", temporaryEnd); !strings.Contains(got, "its effects are empty") {
		t.Errorf("from the end on: %q", got)
	}
	conn := cfg.Connections["cloud"]
	conn.Target = "one"
	cfg.Connections["cloud"] = conn
	if got := cfg.IdleWarning("cloud", clockNow); !strings.Contains(got, "targets reach none") {
		t.Errorf("out of reach: %q", got)
	}
}

// An entry that names no tool is a fault like one of the tools list and locks the connection.
func TestAnInvalidTemporaryToolLocksTheConnection(t *testing.T) {
	cfg := temporaryConfig(t, func(c *Connection) { c.TemporaryTools = untilEnd("acme.cloud.nothing") })
	if err := cfg.AdmitFaults(func(Problem) bool { return true }); err != nil {
		t.Fatal(err)
	}
	var faulty *FaultyConnectionError
	if _, err := cfg.Resolve("cloud", ""); !errors.As(err, &faulty) {
		t.Errorf("Resolve() = %v, want the connection locked", err)
	}
}
