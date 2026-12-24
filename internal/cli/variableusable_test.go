package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Beside a locked vault, and beside an unlocked one that did not approve the connection, the listing and the
// call agree: with a variable for every role both go through, with one missing both report the same reason.
func TestListingAndCallAgreeOnVariables(t *testing.T) {
	for reason, open := range map[string]func(t *testing.T, dir string) *vault.Vault{
		"vault-locked": func(_ *testing.T, dir string) *vault.Vault { return vault.New(dir) },
		"approval-required": func(t *testing.T, dir string) *vault.Vault {
			return unlockedCLIVault(t, dir, trustPhrase)
		},
	} {
		t.Run(reason, func(t *testing.T) {
			server := newTrustServer(t)
			dir := vaultCredentialFixture(t)
			trustConfig(t, dir, trustService{name: "wiki", url: server.URL, certs: server.certPEM()})
			seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, trustPhrase)
			env := map[string]string{"QCONNECT_WIKI_VAULT_TOKEN_ID": "synthetic-from-variable"}
			resolver := func() *secret.Resolver {
				return secret.NewWith(func(name string) string { return env[name] }, nil, nil, &redact.Redactor{}).
					WithVault(open(t, dir), nil)
			}
			check := func(usable bool) {
				t.Helper()
				_, listed, stderr := runWithInput(t, &Options{Secrets: resolver()}, "", "connections",
					"--config", configIn(dir), "--output", "json")
				if got := !strings.Contains(listed, `"unusable"`); got != usable ||
					!usable && !strings.Contains(listed, `"unusable":"`+reason+`"`) {
					t.Errorf("listing = %q, stderr %q, want usable %v", listed, stderr, usable)
				}
				code, _, stderr := invokeTrusted(t, dir, resolver(), "wiki")
				called := mcpTrusted(t, dir, resolver(), "wiki")["wiki#1"]
				if (code == exitOK) != usable || called.IsError == usable {
					t.Errorf("invoke: exit %d, stderr %q, MCP %+v, want success %v", code, stderr, called, usable)
				}
				if !usable && string(mcpCode(t, called)) != reason {
					t.Errorf("MCP code = %s, want %s", mcpCode(t, called), reason)
				}
			}
			check(false)
			if n := server.seen.Load(); n != 0 {
				t.Fatalf("%d requests reached the server without every secret", n)
			}
			env["QCONNECT_WIKI_VAULT_TOKEN_SECRET"] = "synthetic-from-variable-too"
			check(true)
		})
	}
}
