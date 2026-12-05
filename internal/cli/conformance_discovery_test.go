package cli

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// discoveryParity holds what the discovery checks of one provider or tool share: the read-only registry, the
// configuration file, and the count of secret lookups. Its checks use only their own t, so they may run in
// parallel.
type discoveryParity struct {
	reg   *capability.Registry
	path  string
	reads atomic.Int32
}

func (env *discoveryParity) cliJSON(t *testing.T, args ...string) []byte {
	t.Helper()
	code, stdout, stderr := runTools(t, &env.reads, append(args, "--config", env.path, "--output", "json")...)
	if code != exitOK || stderr != "" {
		t.Fatalf("CLI %v exit=%d stderr=%q", args, code, stderr)
	}
	return []byte(stdout)
}

func (env *discoveryParity) mcpOptions() *Options {
	return &Options{Config: env.path, Redactor: &redact.Redactor{}}
}

// checkProvider compares the CLI and MCP views of one provider's tools with the registry.
func (env *discoveryParity) checkProvider(t *testing.T, metadata config.ProviderMetadata) {
	t.Helper()
	noConnection := config.RefusalNoConnection
	want := []application.SearchHit{}
	// A provider with tool groups answers with its groups above 50 tools; the query lists them all.
	indexed := toolSummaries(t, string(env.cliJSON(t, "tools", metadata.ID, "--all", "--query", metadata.ID)))
	for i, descriptor := range env.reg.Provider(metadata.ID) {
		hit := application.SearchHit{
			ID: descriptor.ID, Title: descriptor.Title, Effect: descriptor.Risk.Effect, Reason: noConnection,
			Confirm: descriptor.Risk.Confirmation == capability.ConfirmationRequired,
		}
		// The required arguments are derived from the compact contract, which the application tests
		// check; here both surfaces must publish the same ones.
		if i < len(indexed) {
			hit.Requires = indexed[i].Requires
		}
		want = append(want, hit)
	}
	if !reflect.DeepEqual(indexed, want) {
		t.Errorf("CLI tools %s = %+v, want %+v", metadata.ID, indexed, want)
	}

	searched := []application.SearchHit{}
	arguments := `{"provider":"` + metadata.ID + `","all":true,"limit":50}`
	for {
		input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
			`,"name":"search","arguments":` + arguments + `}}` + "\n"
		responses, stderr := runMCPWithOptions(t, env.reg, input, env.mcpOptions())
		result := toolResultFrom(t, responses["1"])
		if stderr != "" || result.IsError {
			t.Fatalf("MCP search %s: stderr=%q result=%+v", arguments, stderr, result)
		}
		var page application.SearchResponse
		decodeRaw(t, result.Structured, &page)
		searched = append(searched, page.Operations...)
		if !page.HasMore {
			break
		}
		arguments = `{"provider":"` + metadata.ID + `","all":true,"cursor":"` + page.NextCursor + `"}`
	}
	if !reflect.DeepEqual(searched, want) {
		t.Errorf("MCP search %s = %+v, want %+v", metadata.ID, searched, want)
	}
}

// checkDescribe publishes the compact contract by default and the registered descriptor, with its output
// schema as published, on request, and the CLI and the MCP broker publish the same one either way.
func (env *discoveryParity) checkDescribe(t *testing.T, descriptor capability.Descriptor) {
	t.Helper()
	published := application.PublishedDescriptor(descriptor)
	registered, err := json.Marshal(published)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(application.Compact(descriptor))
	if err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{false, true} {
		input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
			`,"name":"describe","arguments":{"operation":"` + descriptor.ID + `","version":` +
			strconv.Itoa(descriptor.Version) + `,"full":` + strconv.FormatBool(full) + `}}}` + "\n"
		described, stderr := runMCPWithOptions(t, env.reg, input, env.mcpOptions())
		if stderr != "" {
			t.Fatalf("MCP describe %s stderr = %q", descriptor.ID, stderr)
		}
		args, want := []string{"describe", descriptor.ID}, compact
		if full {
			args, want = append(args, "--full"), registered
		}
		byCLI := jsonMember(t, env.cliJSON(t, args...), "tool")
		byMCP := jsonMember(t, toolResultFrom(t, described["1"]).Structured, "operation")
		if !jsonEqual(byCLI, want) || !jsonEqual(byMCP, want) {
			t.Errorf("%s full=%t: CLI tool = %s, MCP describe = %s, want %s", descriptor.ID, full, byCLI,
				byMCP, want)
		}
	}
}

// checkCompactIsSmallerAsTOON checks the TOON rendering of one tool's compact contract against its JSON one.
func checkCompactIsSmallerAsTOON(t *testing.T, cfg, id string) {
	t.Helper()
	code, toon, stderr := runTools(t, nil, "describe", id, "--config", cfg)
	if code != exitOK || stderr != "" {
		t.Fatalf("%s: exit=%d stderr=%q", id, code, stderr)
	}
	code, jsonOut, stderr := runTools(t, nil, "describe", id, "--config", cfg, "--output", "json")
	if code != exitOK || stderr != "" {
		t.Fatalf("%s: exit=%d stderr=%q", id, code, stderr)
	}
	if len(toon) >= len(jsonOut) {
		t.Errorf("%s: TOON %d bytes, JSON %d bytes; want TOON smaller:\n%s", id, len(toon),
			len(jsonOut), toon)
	}
	// A key is meant: a model member such as output_schema_version is legitimate in a description or example.
	if strings.Contains(toon, "input_schema:") || strings.Contains(toon, "output_schema:") ||
		strings.Contains(jsonOut, `"input_schema"`) || strings.Contains(jsonOut, `"output_schema"`) {
		t.Errorf("%s: the compact contract repeats a schema", id)
	}
}
