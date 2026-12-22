package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// A decision covers the tools the request had before the passphrase was asked; one an agent adds meanwhile
// stays open and changes nothing on the connection.
func TestRequestsDecideOnlyWhatWasThereBeforeThePassphrase(t *testing.T) {
	const shown, added = "bookstack.pages.update", "bookstack.comments.create"
	for _, tt := range []struct {
		name, result string
		args         []string
	}{
		{"approve by effect", "accepted", []string{"approve", "--as", "effect"}},
		{"approve as list", "accepted", []string{"approve", "--as", "tools"}},
		{"approve one tool", "accepted", []string{"approve", "--as", "effect", "--tool", shown}},
		{"decline", "declined", []string{"decline"}},
		{"block", "blocked", []string{"block"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir, _, _ := priorWorld(t)
			red := &redact.Redactor{}
			opts := &Options{Redactor: red, Secrets: secret.NewWith(os.Getenv, secret.NewMemoryStore(),
				secret.NewFile(dir+"/"+secret.FileName), red).WithVault(vault.New(dir), kitvault.ReadPassphrase)}
			id := priorRequest(t, dir, "wiki", accessrequest.KindAddTools, shown)
			withInteractive(t, true)
			withVaultPassphrase(t, func(string) (string, error) {
				if again := priorRequest(t, dir, "wiki", accessrequest.KindAddTools, added); again != id {
					t.Fatalf("the tool went to request %s, want %s", again, id)
				}
				return priorPassphrase, nil
			})

			args := append([]string{"requests", tt.args[0], id, "--config", configIn(dir), "--output", "json"}, tt.args[1:]...)
			code, stdout, stderr := runWithInput(t, opts, "", args...)
			if code != exitOK {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			var doc requestDecisionDocument
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatalf("%q: %v", stdout, err)
			}
			if !slices.Equal(doc.Tools, []requestToolResult{{shown, tt.result}}) || !slices.Equal(doc.Remaining, []string{added}) {
				t.Errorf("tools %+v, remaining %v, want only %s decided", doc.Tools, doc.Remaining, shown)
			}
			if data, _ := os.ReadFile(configIn(dir)); strings.Contains(string(data), "create") {
				t.Errorf("the added tool reached the connection:\n%s", data)
			}
		})
	}
}
