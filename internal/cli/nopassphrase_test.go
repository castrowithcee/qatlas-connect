package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// wantNoPassphraseStep checks an error text for the vault-locked code with the way to set the passphrase, and
// without the step that opens a locked vault, which cannot help here.
func wantNoPassphraseStep(t *testing.T, text string) {
	t.Helper()
	if !strings.Contains(text, "vault-locked") || !strings.Contains(text, "no passphrase yet") ||
		!strings.Contains(text, "qconnect vault encrypt") || !strings.Contains(text, "qconnect tui") ||
		strings.Contains(text, "vault unlock") || strings.Contains(text, canaryVault) {
		t.Errorf("text = %q, want vault-locked with the way to set the passphrase", text)
	}
}

// vaultWithoutPassphrase is a configuration whose connection reads its secrets from the vault of an earlier
// version, left without a passphrase. It returns the directory and the path of that vault's document.
func vaultWithoutPassphrase(t *testing.T) (dir, document string) {
	t.Helper()
	dir = vaultCredentialFixture(t)
	vaulttest.Unencrypted(t, dir,
		vaulttest.Secret{Credential: "wiki-vault", Role: "token-id", Value: canaryVault},
		vaulttest.Secret{Credential: "wiki-vault", Role: "token-secret", Value: "second-" + canaryVault})
	return dir, filepath.Join(dir, vault.DirName, "secrets.json")
}

// Every command that needs a secret of a vault without a passphrase, or stores one there, ends with
// vault-locked and changes neither the vault nor the configuration.
func TestCommandsRefuseAVaultWithoutAPassphrase(t *testing.T) {
	dir, document := vaultWithoutPassphrase(t)
	withInteractive(t, true)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	before, config := readFile(t, document), readFile(t, configIn(dir))
	for name, args := range map[string][]string{
		"invoke":            {"invoke", "bookstack.pages.list"},
		"invoke by agent":   {"invoke", "bookstack.pages.list", "--agent"},
		"credential set":    {"credential", "set", "wiki-vault", "token-id"},
		"credential delete": {"credential", "delete", "wiki-vault", "token-id", "--yes", "--confirm"},
		"credential rename": {"config", "rename", "credential", "wiki-vault", "renamed"},
		"vault approve":     {"vault", "approve"},
	} {
		input := ""
		if name == "credential set" {
			input = "synthetic-new\n"
		}
		code, stdout, stderr := runWithInput(t, &Options{}, input, append(args, "--config", configIn(dir))...)
		if code != exitRuntime || stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want a runtime error", name, code, stdout, stderr)
		}
		wantNoPassphraseStep(t, stderr)
	}
	if readFile(t, document) != before || readFile(t, configIn(dir)) != config {
		t.Error("the vault or the configuration changed")
	}
}

// An installation whose vault has no passphrase answers a call with vault-locked, the same over the command
// line and MCP. 'vault encrypt' takes every secret over, and the call then goes through.
func TestVaultEncryptMakesALeftOverVaultUsable(t *testing.T) {
	server := newTrustServer(t)
	dir, document := vaultWithoutPassphrase(t)
	trustConfig(t, dir, trustService{name: "wiki", url: server.URL, certs: server.certPEM()})
	// A fresh vault value stands in for the next process, unlocked once the vault has a passphrase.
	fresh := func() *secret.Resolver {
		v := vault.New(dir)
		_, _ = v.Unlock(trustPhrase) // fails while there is no passphrase, which the call then reports
		return secret.NewWith(func(string) string { return "" }, nil, nil, &redact.Redactor{}).WithVault(v, nil)
	}

	code, stdout, stderr := invokeTrusted(t, dir, fresh(), "wiki")
	if code != exitRuntime || stdout != "" {
		t.Errorf("exit %d, stdout %q, want vault-locked", code, stdout)
	}
	wantNoPassphraseStep(t, stderr)
	refused := mcpTrusted(t, dir, fresh(), "wiki")["wiki#1"]
	if !refused.IsError {
		t.Errorf("MCP result = %+v, want an error", refused)
	}
	wantNoPassphraseStep(t, string(refused.Structured))
	if n := server.seen.Load(); n != 0 {
		t.Fatalf("%d requests reached the server without a secret", n)
	}

	withVaultPassphrase(t, sequencedPassphrases(trustPhrase, trustPhrase))
	if code, _, stderr := runWithInput(t, &Options{}, "", "vault", "encrypt", "--config", configIn(dir)); code != exitOK {
		t.Fatalf("vault encrypt: exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(document); !os.IsNotExist(err) {
		t.Errorf("secrets.json after vault encrypt: %v, want it gone", err)
	}
	if code, _, stderr := invokeTrusted(t, dir, fresh(), "wiki"); code != exitOK {
		t.Errorf("after vault encrypt: exit %d, stderr %q", code, stderr)
	}
	if got := mcpTrusted(t, dir, fresh(), "wiki")["wiki#1"]; got.IsError {
		t.Errorf("MCP after vault encrypt = %+v", got)
	}
}

// 'connections' reports a connection of such a vault as unusable, unless variables deliver every secret of it.
func TestConnectionsBesideAVaultWithoutAPassphrase(t *testing.T) {
	dir, _ := vaultWithoutPassphrase(t)
	for _, name := range []string{"", "QCONNECT_WIKI_VAULT_TOKEN_ID", "QCONNECT_WIKI_VAULT_TOKEN_SECRET"} {
		if name != "" {
			t.Setenv(name, "synthetic-from-variable")
		}
		code, stdout, stderr := runWithInput(t, &Options{}, "", "connections", "--config", configIn(dir), "--output", "json")
		want := name != "QCONNECT_WIKI_VAULT_TOKEN_SECRET"
		if code != exitOK || strings.Contains(stdout, `"unusable":"vault-locked"`) != want {
			t.Errorf("after setting %q: exit %d, stdout %q, stderr %q, want unusable %v", name, code, stdout, stderr, want)
		}
	}
}

// 'vault encrypt' names the directory that keeps an encrypted vault the plaintext document lay beside.
func TestVaultEncryptNamesTheEarlierVault(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", "synthetic-earlier", "earlier-phrase")
	other, document := vaultWithoutPassphrase(t)
	if other == dir {
		t.Fatal("one directory for two fixtures")
	}
	if err := os.WriteFile(filepath.Join(dir, vault.DirName, "secrets.json"), []byte(readFile(t, document)), 0o600); err != nil {
		t.Fatal(err)
	}
	withInteractive(t, true)
	withVaultPassphrase(t, sequencedPassphrases("s3cret-phrase", "s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "encrypt", "--config", configIn(dir))
	kept := vault.New(dir).EarlierVaults()
	if code != exitOK || len(kept) != 1 || !strings.Contains(stdout, kept[0]+" keeps the earlier encrypted vault") {
		t.Fatalf("exit %d, stdout %q, stderr %q, kept %v", code, stdout, stderr, kept)
	}
	got, found, _, err := vault.New(dir).Get("wiki-vault", "token-id", offeringPassphrase("s3cret-phrase"))
	if err != nil || !found || got != canaryVault {
		t.Errorf("Get() = found %v, %v, want the secret of the plaintext document", found, err)
	}
}
