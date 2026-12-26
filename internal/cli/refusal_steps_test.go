package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/redact"
)

// refusalConfig writes one wiki connection of the bookstack provider; lines extend the connection.
func refusalConfig(t *testing.T, connections ...string) string {
	t.Helper()
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	return writeConfig(t, `version: 4
services:
  wiki:
    provider: bookstack
    base_url: https://wiki.example.test
credentials:
  reader:
    type: env
    values:
      token-id: REFUSAL_TOKEN_ID
      token-secret: REFUSAL_TOKEN_SECRET
connections:
`+strings.Join(connections, "\n")+"\ndefaults: {}\n")
}

func wikiConnection(name string, extra ...string) string {
	return "  " + name + ":\n    service: wiki\n    credential: reader\n" +
		"    " + strings.Join(extra, "\n    ") + "\n"
}

// mcpInvokeError returns the text of the failed invoke over MCP.
func mcpInvokeError(t *testing.T, cfg, arguments string) string {
	t.Helper()
	input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
		`,"name":"invoke","arguments":` + arguments + `}}` + "\n"
	responses, _ := runMCPWithOptions(t, sharedRegistry(), input, &Options{Config: cfg, Redactor: &redact.Redactor{}})
	result := toolResultFrom(t, responses["1"])
	if !result.IsError {
		t.Fatalf("invoke %s = %+v, want a tool error", arguments, result)
	}
	return result.Content[0].Text
}

const mcpSearchStep = "; call search to find tool IDs, with all also the tools no connection offers"

type refusalCase struct {
	name        string
	connections []string
	tool        string
	explicit    bool
	reason      string
	message     string // part of the message that carries the state
	cli, mcp    string
}

// check runs the refused invoke over the command line and over MCP.
func (tt refusalCase) check(t *testing.T) {
	cfg := refusalConfig(t, tt.connections...)
	args := []string{"invoke", tt.tool, "--confirm", "--arg", "id=1", "--config", cfg}
	arguments := fmt.Sprintf(`{"operation":%q,"confirm":true,"arguments":{"id":1}`, tt.tool)
	if tt.explicit {
		args = append(args, "--connection", "wiki")
		arguments += `,"connection":"wiki"`
	}
	code, stdout, stderr := runTools(t, nil, args...)
	if code != exitUsage || stdout != "" || !strings.Contains(stderr, tt.cli) ||
		!strings.Contains(stderr, tt.message) {
		t.Errorf("CLI: exit=%d stdout=%q stderr=%q, want %q and %q", code, stdout, stderr, tt.cli, tt.message)
	}
	text := mcpInvokeError(t, cfg, arguments+"}")
	if !strings.Contains(text, tt.mcp) || !strings.Contains(text, tt.message) {
		t.Errorf("MCP = %q, want %q and %q", text, tt.mcp, tt.message)
	}
	if tt.reason != "" && (!strings.Contains(stderr, `"reason":"`+tt.reason+`"`) || !strings.Contains(text, tt.reason)) {
		t.Errorf("the reason %q is missing: CLI %q, MCP %q", tt.reason, stderr, text)
	}
}

// A refusal names the next step for its reason, over the command line and over MCP from the same rule: a
// reason a decision of the user changes is asked for on the connection of requestable_on, a connection that
// is off is switched on without a request, and the reason value and the code stay as they were.
func TestRefusalNamesTheNextStepByReason(t *testing.T) {
	const past = "2020-01-01T00:00:00Z"
	askCLI := func(tool, connection string) string {
		return `'qconnect request ` + tool + ` --connection ` + connection + ` --reason "<why>"' asks for the tool`
	}
	askMCP := func(tool, connection string) string {
		return "call invoke with operation qconnect.request and connection " + connection + " to ask for the tool " + tool
	}
	for _, tt := range []refusalCase{
		{"effect, named connection", []string{wikiConnection("wiki", "effects: [read]")}, "bookstack.pages.delete", true,
			"effect-not-permitted", "", askCLI("bookstack.pages.delete", "wiki"), askMCP("bookstack.pages.delete", "wiki")},
		{"effect, selected connection", []string{wikiConnection("wiki", "effects: [read]")}, "bookstack.pages.delete", false,
			"", "", askCLI("bookstack.pages.delete", "wiki"), askMCP("bookstack.pages.delete", "wiki")},
		{"tools list", []string{wikiConnection("wiki", "tools: [bookstack.pages.get]")}, "bookstack.pages.delete", true,
			"not-in-tools-list", "", askCLI("bookstack.pages.delete", "wiki"), askMCP("bookstack.pages.delete", "wiki")},
		{"temporary tool past its end", []string{wikiConnection("wiki", "effects: [read]",
			"temporary_tools: [{tool: bookstack.pages.delete, until: "+past+"}]")}, "bookstack.pages.delete", true,
			"effect-not-permitted", "", askCLI("bookstack.pages.delete", "wiki"), askMCP("bookstack.pages.delete", "wiki")},
		{"allow-list", []string{wikiConnection("wiki", "effects: [read, create, update, delete, execute]")},
			"bookstack.roles.delete", true, "requires-tool-allow-list", "",
			askCLI("bookstack.roles.delete", "wiki"), askMCP("bookstack.roles.delete", "wiki")},
		{"switched off", []string{wikiConnection("wiki", "disabled: true")}, "bookstack.pages.get", true,
			"connection-disabled", "the user switched it off",
			"switch on connection wiki in 'qconnect tui'; no request is needed",
			"ask the user to switch on connection wiki in 'qconnect tui'; do not request the tool"},
		{"expired", []string{wikiConnection("wiki", "active_until: "+past)}, "bookstack.pages.get", true,
			"connection-disabled", "its active_until has passed",
			"extend active_until of connection wiki in 'qconnect tui'; no request is needed",
			"ask the user to extend active_until of connection wiki in 'qconnect tui'; do not request the tool"},
		{"faulty", []string{wikiConnection("wiki", "active_until: soon")}, "bookstack.pages.get", true,
			"connection-invalid", "does not offer tool",
			"correct the faulty connection wiki in 'qconnect tui'; 'qconnect config validate' names the fault",
			"ask the user to correct the faulty connection wiki in 'qconnect tui'; do not request the tool"},
		{"every connection off", []string{wikiConnection("lapsed", "active_until: "+past),
			wikiConnection("wiki", "disabled: true")}, "bookstack.pages.get", false, "",
			"its active_until has passed", "extend active_until of connection lapsed in 'qconnect tui'",
			"ask the user to extend active_until of connection lapsed in 'qconnect tui'"},
	} {
		t.Run(tt.name, tt.check)
	}
}

// A switched-off connection is never the target of a request, so no step asks for one.
func TestRefusalOfAnOffConnectionNeverNamesARequest(t *testing.T) {
	cfg := refusalConfig(t, wikiConnection("wiki", "disabled: true", "effects: [read]"))
	_, _, stderr := runTools(t, nil, "invoke", "bookstack.pages.delete", "--connection", "wiki", "--confirm", "--arg", "id=1",
		"--config", cfg)
	if strings.Contains(stderr, "qconnect request") {
		t.Errorf("stderr = %q, want no request", stderr)
	}
}

// A search without all that lists nothing because no connection offers the matches says how many exist and
// how to list them, as the CLI does on stderr, from the one field of the core.
func TestEmptySearchNamesTheNotOfferedMatches(t *testing.T) {
	cfg, _, _ := catalogEnvironment(t)
	_, stdout, stderr := runTools(t, nil, "tools", "lexware", "--config", cfg)
	hint := strings.TrimSuffix(strings.TrimPrefix(stderr, "qconnect: "), "\n")
	if stdout != "tools: []\n" || !strings.Contains(hint, "search with all") {
		t.Fatalf("CLI stdout=%q stderr=%q", stdout, stderr)
	}
	search := func(arguments string) map[string]any {
		input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
			`,"name":"search","arguments":` + arguments + `}}` + "\n"
		responses, _ := runMCPWithOptions(t, sharedRegistry(), input, &Options{Config: cfg, Redactor: &redact.Redactor{}})
		var body map[string]any
		if err := json.Unmarshal([]byte(toolResultFrom(t, responses["1"]).Content[0].Text), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	if got := search(`{"provider":"lexware"}`)["hint"]; got != hint {
		t.Errorf("MCP hint = %v, want %q", got, hint)
	}
	for _, arguments := range []string{`{"provider":"lexware","all":true}`, `{"query":"absent"}`, `{"provider":"bookstack"}`} {
		if got, ok := search(arguments)["hint"]; ok {
			t.Errorf("search %s hint = %v, want none", arguments, got)
		}
	}
}
