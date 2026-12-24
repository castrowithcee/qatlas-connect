package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The connections step names the temporary tools that run with their end, on the command line and over MCP alike,
// and leaves the field out for a connection without one.
func TestConnectionsNameTheRunningTemporaryTools(t *testing.T) {
	const until, past = "2130-01-02T10:00:00Z", "2020-01-02T10:00:00Z"
	cfg := refusalConfig(t,
		wikiConnection("empty", "tools: []", "temporary_tools: [{tool: bookstack.pages.delete, until: "+until+"}]"),
		wikiConnection("over", "tools: []", "temporary_tools: [{tool: bookstack.pages.delete, until: "+past+"}]"),
		wikiConnection("reader", "effects: [read]", "temporary_tools: [{tool: bookstack.pages.*, until: "+until+"}]"))

	code, plain, stderr := runTools(t, nil, "connections", "--config", cfg)
	if code != exitOK || stderr != "" || strings.Count(plain, until) != 2 || strings.Contains(plain, past) {
		t.Errorf("exit=%d stderr=%q\n%s", code, stderr, plain)
	}
	_, out, _ := runTools(t, nil, "connections", "--config", cfg, "--output", "json")
	var document application.ConnectionsResponse
	if err := json.Unmarshal([]byte(out), &document); err != nil {
		t.Fatal(err)
	}
	for _, c := range document.Connections {
		want := map[string]string{"empty": "listed bookstack.pages.delete", "over": "none", "reader": "all-permitted bookstack.pages.*"}[c.Name]
		got := c.Tools
		for _, tool := range c.TemporaryTools {
			got += " " + tool.Tool
			if tool.Until != until {
				t.Errorf("%s: until %q", c.Name, tool.Until)
			}
		}
		if got != want {
			t.Errorf("%s = %q, want %q", c.Name, got, want)
		}
	}
	if strings.Count(out, `"temporary_tools"`) != 2 {
		t.Errorf("the field is not left out without a running tool: %s", out)
	}

	input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
		`,"name":"search","arguments":{"list":"connections"}}}` + "\n"
	responses, _ := runMCPWithOptions(t, sharedRegistry(), input, &Options{Config: cfg, Redactor: &redact.Redactor{}})
	if got := toolResultFrom(t, responses["1"]); !bytes.Equal(bytes.TrimSpace([]byte(out)), got.Structured) {
		t.Errorf("MCP = %s, want %s", got.Structured, out)
	}
}
