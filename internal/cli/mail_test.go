package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// A mailbox of any provider is read and written through the command line and through MCP.
func TestMailReadsAndWritesOverCLIAndMCP(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", t.TempDir())
	servers := mailtest.New(t, mailtest.Behaviour{})
	servers.Folder(t, "Sent", imap.MailboxAttrSent)
	account := map[string]string{}
	for i, role := range []string{"username", "password"} {
		account[role] = "TEST_MAIL_" + strings.ToUpper(role)
		t.Setenv(account[role], []string{"login-name", servers.Password}[i])
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	store := config.NewStore(path, sharedRegistry())
	cfg := store.New()
	for _, err := range []error{
		cfg.SetService("post", config.Service{Provider: "mail", Addresses: servers.Addresses(false),
			CACertificates: servers.PEM}),
		cfg.SetCredential("account", config.Credential{Type: config.CredentialTypeEnv,
			Values: account}),
		cfg.SetConnection("office", config.Connection{Service: "post", Credential: "account",
			Targets: []string{"mailbox/box@example.test"}, Files: config.Files{Read: []string{t.TempDir()}},
			Tools: []string{"mail.folders.list", "mail.messages.send"}}),
		store.Save(cfg),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	const send = `{"to":["a@example.test"],"subject":"s","body":"b"}`
	for _, c := range []struct{ operation, arguments, want string }{
		{"mail.folders.list", `{}`, "INBOX"},
		{"mail.messages.send", send, "copy_stored"},
	} {
		code, stdout, stderr := runWithInput(t, &Options{Redactor: &redact.Redactor{}}, c.arguments,
			"invoke", c.operation, "--connection", "office", "--config", path, "--confirm")
		if code != exitOK || !strings.Contains(stdout, c.want) {
			t.Fatalf("CLI %s: exit %d, stdout %q, stderr %q", c.operation, code, stdout, stderr)
		}
		params, err := json.Marshal(map[string]any{"operation": c.operation, "connection": "office", "confirm": true,
			"arguments": json.RawMessage(c.arguments)})
		if err != nil {
			t.Fatal(err)
		}
		responses, _ := runMCPWithOptions(t, sharedRegistry(), `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{`+
			mcpTestMeta+`,"name":"invoke","arguments":`+string(params)+`}}`+"\n",
			&Options{Config: path, Redactor: &redact.Redactor{}})
		result := toolResultFrom(t, responses["1"])
		if result.IsError || !strings.Contains(result.Content[0].Text, c.want) {
			t.Fatalf("MCP %s: %q", c.operation, result.Content[0].Text)
		}
	}
	if sent := strings.Count(servers.SMTPWire.String(), "MAIL FROM:<box@example.test>"); sent != 2 {
		t.Errorf("sent %d messages, want one by the command line and one by MCP", sent)
	}
}
