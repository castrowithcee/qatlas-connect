package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// At a terminal that could answer, a call that finds the vault locked ends with vault-locked and the way to
// unlock it, and never asks for the passphrase.
func TestCallsNeverAskForTheVaultPassphrase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "phrase-for-tests")
	registry := waitRegistryWith(t, func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
		_ *redact.Redactor, _ json.RawMessage) (any, error) {
		_, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, "token-id")
		return map[string]any{"result": "pass"}, err
	})
	for _, args := range [][]string{{"invoke", "bookstack.pages.get"}, {"wait", "bookstack.pages.wait"}} {
		asked := false
		redactor := &redact.Redactor{}
		opts := &Options{Input: strings.NewReader(""), Redactor: redactor,
			Secrets: secret.NewWith(func(string) string { return "" }, nil, nil, redactor).WithVault(vault.New(dir),
				func(string) (string, error) { asked = true; return "phrase-for-tests", nil })}
		var stdout, stderr bytes.Buffer
		code := run(newRootCommand(opts, registry), opts, append(args, "--config", configIn(dir)), &stdout, &stderr)
		text := stderr.String()
		if asked || code != exitRuntime || stdout.Len() != 0 || !strings.Contains(text, "vault-locked") ||
			!strings.Contains(text, "qconnect vault unlock") || !strings.Contains(text, "then try again") {
			t.Errorf("%s: asked %v, exit %d, stdout %q, stderr %q, want vault-locked without a question",
				args[0], asked, code, stdout.String(), text)
		}
	}
}
