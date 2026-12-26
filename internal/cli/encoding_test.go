package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const htmlText = "a&b <c>"

// encodingRegistry holds one tool whose texts and schema carry the characters HTML escaping would rewrite.
// Its output schema has a required string, which describe relaxes and so encodes anew.
func encodingRegistry(t *testing.T, handler capability.Handler) (*capability.Registry, string) {
	t.Helper()
	base, path := mcpTestRegistry(t, handler)
	registered, handle, ok := base.Lookup("fake.pages.get")
	if !ok {
		t.Fatal("no base tool")
	}
	registered.Title, registered.Description = htmlText, htmlText
	registered.OutputSchema = json.RawMessage(`{"type":"object","properties":{"text":{"type":"string",` +
		`"description":"` + htmlText + `"}},"required":["text"]}`)
	registry := capability.NewRegistry()
	if err := registry.RegisterProvider(config.ProviderMetadata{ID: "fake", Name: "Fake"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register("fake", capability.Operation{Descriptor: registered, Handler: handle}); err != nil {
		t.Fatal(err)
	}
	return registry, vaulted(t, registry, path)
}

// encodingOutputs runs every discovery step and one invoke over the CLI and MCP and returns what each wrote.
func encodingOutputs(t *testing.T, registry *capability.Registry, path string, redactor *redact.Redactor) []string {
	t.Helper()
	var outputs []string
	for _, args := range [][]string{
		{"tools", "fake", "--output", "json"}, {"tools", "fake"}, {"describe", "fake.pages.get", "--output", "json"},
		{"invoke", "fake.pages.get", "--connection", "primary"},
	} {
		var stdout, stderr bytes.Buffer
		options := &Options{Redactor: redactor}
		run(newRootCommand(options, registry), options, append(args, "--config", path), &stdout, &stderr)
		outputs = append(outputs, stdout.String()+stderr.String())
	}
	for _, call := range []string{
		`"name":"search","arguments":{}`, `"name":"describe","arguments":{"operation":"fake.pages.get"}`,
		`"name":"invoke","arguments":{"operation":"fake.pages.get","connection":"primary","arguments":{}}`,
	} {
		var stdout, stderr bytes.Buffer
		server := newMCPServer(&Options{Config: path, Redactor: redactor}, registry, &stdout, &stderr)
		input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta + `,` + call + `}}` + "\n"
		if err := server.serve(context.Background(), strings.NewReader(input)); err != nil {
			t.Fatal(err)
		}
		if strings.Count(stdout.String(), "\n") != 1 || !strings.HasSuffix(stdout.String(), "}\n") {
			t.Errorf("MCP answer is not one line: %q", stdout.String())
		}
		outputs = append(outputs, stdout.String()+stderr.String())
	}
	return outputs
}

func TestOutputsKeepHTMLCharactersReadable(t *testing.T) {
	t.Setenv("QCONNECT_CREDENTIAL_STORE", "none")
	registry, path := encodingRegistry(t, func(context.Context, *config.Resolved, *secret.Resolver,
		*redact.Redactor, json.RawMessage) (any, error) {
		return map[string]any{"text": htmlText}, nil
	})
	for i, out := range encodingOutputs(t, registry, path, &redact.Redactor{}) {
		if !strings.Contains(out, htmlText) || strings.Contains(out, `\u0026`) || strings.Contains(out, `\u003`) {
			t.Errorf("output %d = %s", i, out)
		}
	}
}

func TestOutputsRedactSecretsWithHTMLCharacters(t *testing.T) {
	t.Setenv("QCONNECT_CREDENTIAL_STORE", "none")
	const canary = "p&ss<w>rd-4821"
	escaped := `p\u0026ss\u003cw\u003erd-4821`
	redactor := &redact.Redactor{}
	redactor.Add(canary)
	fail := false
	registry, path := encodingRegistry(t, func(context.Context, *config.Resolved, *secret.Resolver,
		*redact.Redactor, json.RawMessage) (any, error) {
		if fail {
			return nil, errors.New("provider failed with " + canary + " and " + escaped)
		}
		return map[string]any{"text": canary, "long": "x=" + canary + "&y", "quoted": `{"k":"` + escaped + `"}`,
			"nested": []any{map[string]any{"in": "a " + canary}}}, nil
	})
	for _, fail = range []bool{false, true} {
		for i, out := range encodingOutputs(t, registry, path, redactor) {
			if strings.Contains(out, "ss<w>") || strings.Contains(out, `ss\u003cw`) {
				t.Errorf("fail=%v output %d leaks the secret: %s", fail, i, out)
			}
			// The last output of each surface is the invoke itself.
			if (i == 3 || i == 6) && !strings.Contains(out, redact.Marker) {
				t.Errorf("fail=%v output %d carries no marker: %s", fail, i, out)
			}
		}
	}
}

func TestOutputsRedactSecretsInMemberNames(t *testing.T) {
	t.Setenv("QCONNECT_CREDENTIAL_STORE", "none")
	for _, canary := range []string{"canary-4821", "p&ss<w>rd-4821"} {
		redactor := &redact.Redactor{}
		// The second secret equals a member the output schema names.
		redactor.Add(canary, "text")
		registry, path := encodingRegistry(t, func(context.Context, *config.Resolved, *secret.Resolver,
			*redact.Redactor, json.RawMessage) (any, error) {
			return map[string]any{"text": "kept", canary: "first", redact.Marker: "second"}, nil
		})
		outputs := encodingOutputs(t, registry, path, redactor)
		// The last output of each surface is the invoke itself.
		for _, i := range []int{3, 6} {
			out := outputs[i]
			if strings.Contains(out, "4821") {
				t.Errorf("output %d leaks the secret: %s", i, out)
			}
			for _, want := range []string{"text", "kept", redact.Marker + " (2)", "first", "second"} {
				if !strings.Contains(out, want) {
					t.Errorf("output %d lacks %q: %s", i, want, out)
				}
			}
		}
	}
}
