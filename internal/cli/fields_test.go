package cli

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// listRegistry adds a tool with a result list, one without, and one with default fields to the fake
// registry; calls counts how often a handler ran.
func listRegistry(t *testing.T, calls *atomic.Int32) *capability.Registry {
	t.Helper()
	registry := fakeRegistry(t)
	descriptor := func(id, output string) capability.Descriptor {
		return capability.Descriptor{
			ID: id, Version: 1, Title: id, Description: id, Provider: "bookstack",
			Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test-data"},
			InputSchema:  json.RawMessage(`{"type":"object","additionalProperties":false}`),
			OutputSchema: json.RawMessage(output),
		}
	}
	handler := func(answer map[string]any) capability.Handler {
		return func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
			calls.Add(1)
			return answer, nil
		}
	}
	err := registry.Register("bookstack",
		capability.Operation{
			Descriptor: descriptor("bookstack.things.list", `{"type":"object","properties":{"things":{"type":"array",`+
				`"items":{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"},`+
				`"note":{"type":"string"}}}},"has_more":{"type":"boolean"},"next_cursor":{"type":"string"}},`+
				`"required":["things","has_more"],"additionalProperties":false}`),
			Handler: handler(map[string]any{"things": []any{map[string]any{"id": 1, "name": "a", "note": "n"}},
				"has_more": true, "next_cursor": "c1"}),
		},
		capability.Operation{
			Descriptor: descriptor("bookstack.things.get", `{"type":"object","properties":{"id":{"type":"integer"}},`+
				`"required":["id"],"additionalProperties":false}`),
			Handler: handler(map[string]any{"id": 1}),
		},
		capability.Operation{
			Descriptor: func() capability.Descriptor {
				d := descriptor("bookstack.things.read", `{"type":"object","properties":{"id":{"type":"integer"},`+
					`"body":{"type":"string"},"body_truncated":{"type":"boolean"},"detail":{"type":"string"},`+
					`"truncated":{"type":"boolean"}},"required":["id","detail"],"additionalProperties":false}`)
				d.DefaultFields = []string{"id", "body"}
				return d
			}(),
			Handler: handler(map[string]any{"id": 1, "body": "b", "body_truncated": true, "detail": "d",
				"truncated": false}),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

const fieldsWant = `{"has_more":true,"next_cursor":"c1","things":[{"id":1,"name":"a"}]}`

// --fields over the CLI and fields over MCP select the same members and leave the envelope of the result.
func TestFieldsSelectAlikeOverCLIAndMCP(t *testing.T) {
	config := bookstackConfig(t, "https://example.invalid")
	var calls atomic.Int32
	registry := listRegistry(t, &calls)
	vaulted(t, registry, config)

	for _, args := range [][]string{{"--fields", "id,name"}, {"--fields", "id", "--fields", "name"}} {
		var stdout, stderr strings.Builder
		opts := &Options{Input: strings.NewReader(""), Secrets: callSecrets(config, nil)}
		full := append([]string{"invoke", "bookstack.things.list", "--config", config}, args...)
		if code := run(newRootCommand(opts, registry), opts, full, &stdout, &stderr); code != exitOK {
			t.Fatalf("%v: exit=%d stderr=%q", args, code, stderr.String())
		}
		if _, _, _, result := invokeResult(t, stdout.String()); string(result) != fieldsWant {
			t.Fatalf("%v: CLI result = %s, want %s", args, result, fieldsWant)
		}
	}

	input := `{"jsonrpc":"2.0","id":"ok","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.list","fields":["id","name"]}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"bad","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.list","fields":["id","nam"]}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"object","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.get","fields":["id"]}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"default","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.read"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"full","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.read","full":true}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"detail","method":"tools/call","params":{` + mcpTestMeta + `,"name":"invoke",` +
		`"arguments":{"operation":"bookstack.things.read","fields":["detail"]}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"describe-read","method":"tools/call","params":{` + mcpTestMeta + `,"name":"describe",` +
		`"arguments":{"operation":"bookstack.things.read"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"describe","method":"tools/call","params":{` + mcpTestMeta + `,"name":"describe",` +
		`"arguments":{"operation":"bookstack.things.list"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":"describe-get","method":"tools/call","params":{` + mcpTestMeta + `,"name":"describe",` +
		`"arguments":{"operation":"bookstack.things.get"}}}` + "\n"
	responses, _ := runMCPWithOptions(t, registry, input, &Options{Config: config, Redactor: &redact.Redactor{}})

	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	ok := toolResultFrom(t, responses[`"ok"`])
	if ok.IsError {
		t.Fatalf("fields call failed: %s", ok.Content[0].Text)
	}
	decodeRaw(t, ok.Structured, &envelope)
	if string(envelope.Result) != fieldsWant {
		t.Fatalf("MCP result = %s, want %s", envelope.Result, fieldsWant)
	}
	refused := toolResultFrom(t, responses[`"bad"`])
	if want := `invalid-request: unknown field "nam" (did you mean "name"?); valid fields: id, name, note`; !refused.IsError ||
		refused.Content[0].Text != want {
		t.Errorf("bad = %+v, want %q", refused.Content, want)
	}
	// A result without a list selects among its own members; default fields narrow it unless full is set.
	for id, want := range map[string]string{
		`"object"`:  `{"id":1}`,
		`"default"`: `{"body":"b","body_truncated":true,"id":1,"truncated":false}`,
		`"full"`:    `{"body":"b","body_truncated":true,"detail":"d","id":1,"truncated":false}`,
		`"detail"`:  `{"detail":"d","truncated":false}`,
	} {
		answer := toolResultFrom(t, responses[id])
		if answer.IsError {
			t.Fatalf("%s failed: %s", id, answer.Content[0].Text)
		}
		var envelope struct {
			Result json.RawMessage `json:"result"`
		}
		decodeRaw(t, answer.Structured, &envelope)
		if string(envelope.Result) != want {
			t.Errorf("%s = %s, want %s", id, envelope.Result, want)
		}
	}
	if text := toolResultFrom(t, responses[`"describe-read"`]).Content[0].Text; !strings.Contains(text,
		`"selectable_fields":["detail"]`) || strings.Contains(text, `{"name":"detail"`) {
		t.Errorf("describe of a tool with default fields = %s", text)
	}
	if !strings.Contains(toolResultFrom(t, responses[`"describe"`]).Content[0].Text,
		`"selectable_fields":["id","name","note"]`) ||
		strings.Contains(toolResultFrom(t, responses[`"describe-get"`]).Content[0].Text, "selectable_fields") {
		t.Errorf("describe does not name the selectable fields of the list tool alone")
	}
	if got := calls.Load(); got != 7 {
		t.Fatalf("handler ran %d times, want 7: the refused call must not reach the provider", got)
	}

	var stdout, stderr strings.Builder
	opts := &Options{Input: strings.NewReader(""), Secrets: callSecrets(config, nil)}
	if code := run(newRootCommand(opts, registry), opts,
		[]string{"invoke", "bookstack.things.read", "--config", config, "--full"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("--full: exit=%d stderr=%q", code, stderr.String())
	}
	if _, _, _, result := invokeResult(t, stdout.String()); !strings.Contains(string(result), `"detail":"d"`) {
		t.Fatalf("--full result = %s", result)
	}

	// The CLI refuses the same requests, before any provider, with the same message.
	calls.Store(0)
	for _, tc := range []struct{ tool, fields, want string }{
		{"bookstack.things.list", "id,nam", `unknown field "nam"`},
		{"bookstack.things.get", "nme", `unknown field "nme"`},
	} {
		var stdout, stderr strings.Builder
		opts := &Options{Input: strings.NewReader(""), Secrets: callSecrets(config, nil)}
		code := run(newRootCommand(opts, registry), opts,
			[]string{"invoke", tc.tool, "--config", config, "--fields", tc.fields}, &stdout, &stderr)
		if code == exitOK || !strings.Contains(stderr.String(), "invalid-request") || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%s: exit=%d stderr=%q", tc.tool, code, stderr.String())
		}
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("handler ran %d times for refused CLI requests", got)
	}
}
