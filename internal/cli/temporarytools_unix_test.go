//go:build linux || darwin

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

var (
	temporaryEnd        = time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC)
	temporarySelections = []string{"effects: [read]", "tools: [bookstack.pages.list]"}
)

// secretRegistry registers bookstack.pages.list and bookstack.pages.update, whose handlers read the secret of the
// connection.
func secretRegistry(t *testing.T) *capability.Registry {
	t.Helper()
	registry := capability.NewRegistry()
	registerBookstackTestMetadata(t, registry)
	schema := json.RawMessage(`{"type":"object"}`)
	for id, effect := range map[string]capability.Effect{"bookstack.pages.list": capability.EffectRead,
		"bookstack.pages.update": capability.EffectUpdate} {
		descriptor := capability.Descriptor{ID: id, Version: 1, Description: "Test", Provider: "bookstack",
			Risk: capability.Risk{Effect: effect, Idempotency: capability.IdempotencySafe,
				Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
			InputSchema: schema, OutputSchema: schema}
		if effect != capability.EffectRead {
			descriptor.Risk.Confirmation = capability.ConfirmationRequired
		}
		handler := func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, _ *redact.Redactor,
			_ json.RawMessage) (any, error) {
			_, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token-id")
			return map[string]any{"done": true}, err
		}
		if err := registry.Register("bookstack", capability.Operation{Descriptor: descriptor, Handler: handler}); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}

// writeTemporary writes the vault fixture's configuration with selection and, where until is set, the update tool
// offered until then.
func writeTemporary(t *testing.T, dir, selection, until string) {
	t.Helper()
	fields := "    credential: wiki-vault\n    " + selection + "\n"
	if until != "" {
		fields += "    temporary_tools: [{tool: bookstack.pages.update, until: " + until + "}]\n"
	}
	// The connection model offers more for good, so only the temporary tool itself keeps its token from covering.
	model := "  model:\n    service: wiki\n    credential: wiki-vault\n    effects: [read, update]\ndefaults:"
	data := strings.Replace(vaultCredentialConfig, "    credential: wiki-vault\n", fields, 1)
	data = strings.Replace(data, "defaults:", model, 1)
	if err := os.WriteFile(configIn(dir), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// temporaryWorld is the vault fixture with a connection that selects by selection, approved by a person, a vault
// process that serves it, an agent token whose model it is, and a clock of its own.
type temporaryWorld struct {
	t         *testing.T
	dir       string
	selection string
	v         *vault.Vault
	registry  *capability.Registry
	now       time.Time
	mcp       *mcpServer
	mcpOut    bytes.Buffer
}

func newTemporaryWorld(t *testing.T, selection string) *temporaryWorld {
	t.Helper()
	w := &temporaryWorld{t: t, dir: encryptedVaultFixture(t, ""), selection: selection, registry: secretRegistry(t)}
	writeTemporary(t, w.dir, selection, "")
	w.v = vault.New(w.dir)
	if _, err := w.v.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	approveConnections(t, w.dir, w.v)
	withInteractive(t, true)
	// The model is another connection: a change of a model itself is never covered.
	token := createAgentToken(t, w.dir, "kunde-a", "model")
	serveVaultInProcessWith(t, w.dir, vaultproc.ServerOptions{Tokens: true, Execute: executeInvokes(
		func(path, home string) (*capability.Registry, *config.Config, error) {
			cfg, err := config.LoadFor(path, home, w.registry)
			return w.registry, cfg, err
		}, func() time.Time { return w.now })})
	withInteractive(t, false)
	original := lookupAgentToken
	lookupAgentToken = func() (string, string, error) { return token, vault.AgentTokenEnv, nil }
	t.Cleanup(func() { lookupAgentToken = original })
	w.mcp = newMCPServer(w.options(), w.registry, &w.mcpOut, io.Discard)
	return w
}

func (w *temporaryWorld) options() *Options {
	return &Options{Config: configIn(w.dir), Input: strings.NewReader(""), Redactor: &redact.Redactor{},
		clock: func() time.Time { return w.now }}
}

// invoke runs tool with the CLI and returns everything it printed.
func (w *temporaryWorld) invoke(tool string) string {
	w.t.Helper()
	var stdout, stderr bytes.Buffer
	o := w.options()
	run(newRootCommand(o, w.registry), o, []string{"invoke", tool, "--connection", "wiki", "--confirm", "--config",
		configIn(w.dir)}, &stdout, &stderr)
	return stdout.String() + stderr.String()
}

// ask sends tool to the one MCP server of the world and returns the text of each answer.
func (w *temporaryWorld) ask(tool string) (search, describe, invoke string) {
	w.t.Helper()
	w.mcpOut.Reset()
	var input strings.Builder
	for name, arguments := range map[string]string{"search": `{"connection":"wiki"}`,
		"describe": `{"operation":"` + tool + `","connection":"wiki"}`,
		"invoke":   `{"operation":"` + tool + `","connection":"wiki","arguments":{},"confirm":true}`} {
		input.WriteString(`{"jsonrpc":"2.0","id":"` + name + `","method":"tools/call","params":{` + mcpTestMeta +
			`,"name":"` + name + `","arguments":` + arguments + `}}` + "\n")
	}
	if err := w.mcp.serve(context.Background(), strings.NewReader(input.String())); err != nil {
		w.t.Fatal(err)
	}
	answers := decodeMCPResponses(w.t, w.mcpOut.String())
	text := func(id string) string { return toolResultFrom(w.t, answers[`"`+id+`"`]).Content[0].Text }
	return text("search"), text("describe"), text("invoke")
}

const (
	ownTool, temporaryTool = "bookstack.pages.list", "bookstack.pages.update"
	toolRan, toolRefused   = `"done":true`, "unsupported-capability"
)

// wantRuns checks that the temporary tool is offered everywhere, or nowhere, and the connection's own tool always.
func (w *temporaryWorld) wantRuns(at string, runs bool) {
	w.t.Helper()
	search, describe, invoke := w.ask(temporaryTool)
	if strings.Contains(search, temporaryTool) != runs || strings.Contains(describe, toolRefused) == runs ||
		strings.Contains(invoke, toolRefused) == runs || strings.Contains(invoke, toolRan) != runs {
		w.t.Errorf("%s: MCP search %s, describe %s, invoke %s, want offered %v", at, search, describe, invoke, runs)
	}
	if got := w.invoke(temporaryTool); strings.Contains(got, toolRan) != runs || strings.Contains(got, toolRefused) == runs {
		w.t.Errorf("%s: CLI %q, want offered %v", at, got, runs)
	}
	if _, _, invoke := w.ask(ownTool); !strings.Contains(invoke, toolRan) || !strings.Contains(w.invoke(ownTool), toolRan) {
		w.t.Errorf("%s: the connection's own tool stopped: %s", at, invoke)
	}
}

// wantUnapproved checks that tool ends with approval-required over the CLI and MCP, also once the agent token was
// asked to approve the change.
func (w *temporaryWorld) wantUnapproved(at, tool string) {
	w.t.Helper()
	for _, asked := range []string{"", ", after the agent token"} {
		if asked != "" {
			code, stdout, stderr := runWithInput(w.t, &Options{}, "", "vault", "approve", "--config", configIn(w.dir))
			if code != exitUsage || !strings.Contains(stderr, "wiki (update): temporary tools") {
				w.t.Errorf("%s: approve with the agent token: exit %d, %q, %q, want it refused", at, code, stdout, stderr)
			}
		}
		_, _, invoke := w.ask(tool)
		if got := w.invoke(tool); !strings.Contains(got, "approval-required") || !strings.Contains(invoke, "approval-required") {
			w.t.Errorf("%s%s: %s: CLI %q, MCP %s, want approval-required", at, asked, tool, got, invoke)
		}
	}
}

// One MCP server and the CLI run an approved temporary tool until its end and refuse it from then on, while the
// other tool of the connection goes on without a new approval.
func TestATemporaryToolRunsUntilItsEnd(t *testing.T) {
	for _, selection := range temporarySelections {
		t.Run(selection, func(t *testing.T) {
			w := newTemporaryWorld(t, selection)
			w.now = temporaryEnd.Add(-time.Second)
			writeTemporary(t, w.dir, selection, "2030-01-02T10:00:00Z")
			approveConnections(t, w.dir, w.v)
			w.wantRuns("before the end", true)
			w.now = temporaryEnd
			w.wantRuns("at the end", false)
		})
	}
}

// A temporary tool that is added or lengthened in the file alone is never reached, with or without an agent token.
func TestATemporaryToolNeedsAPersonsApproval(t *testing.T) {
	for _, selection := range temporarySelections {
		t.Run(selection, func(t *testing.T) {
			w := newTemporaryWorld(t, selection)
			w.now = temporaryEnd.Add(-time.Second)
			writeTemporary(t, w.dir, selection, "2030-01-02T10:00:00Z")
			w.wantUnapproved("added", temporaryTool)
			w.wantUnapproved("added", ownTool)

			approveConnections(t, w.dir, w.v)
			w.now = temporaryEnd
			writeTemporary(t, w.dir, selection, "2030-01-02T11:00:00Z")
			w.wantUnapproved("lengthened", temporaryTool)
		})
	}
}
