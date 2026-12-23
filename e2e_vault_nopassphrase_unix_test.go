//go:build linux || darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

const (
	leftOverID     = "canary-leftover-id-83b1c7"
	leftOverSecret = "canary-leftover-secret-0d92fe"
	leftOverPhrase = "canary-leftover-phrase-7ab4"
)

// leftOverRunner is an installation whose vault an earlier version left without a passphrase, with a connection
// that reads its secrets from it. document is the vault's plaintext document.
func leftOverRunner(t *testing.T) (c *runner, document string) {
	t.Helper()
	dir := t.TempDir()
	bin := buildBinary(t, dir)
	server := mock(t, "Token "+leftOverID+":"+leftOverSecret, []map[string]any{page(1, "Vault Runbook")}, "<p>x</p>")
	configPath := filepath.Join(dir, "config.yaml")
	config := fmt.Sprintf("version: 4\nservices:\n  wiki:\n    provider: bookstack\n    base_url: %s\n%s"+
		"credentials:\n  vault-reader:\n    type: vault\nconnections:\n  wiki:\n    service: wiki\n    credential: vault-reader\n",
		server.URL, mockCertificates(t))
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	vaulttest.Unencrypted(t, dir,
		vaulttest.Secret{Credential: "vault-reader", Role: "token-id", Value: leftOverID},
		vaulttest.Secret{Credential: "vault-reader", Role: "token-secret", Value: leftOverSecret})
	return &runner{bin: bin, seen: &strings.Builder{}, env: []string{
		"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "QCONNECT_CONFIG=" + configPath,
		"XDG_RUNTIME_DIR=" + shortRuntimeDir(t), secret.StoreSelector + "=none",
	}}, filepath.Join(dir, vault.DirName, "secrets.json")
}

// openLeftOverVault sets the missing passphrase at a terminal and unlocks the vault, whose process ends with
// the test.
func openLeftOverVault(t *testing.T, c *runner) {
	t.Helper()
	setting := *c
	setting.prompt = "passphrase to encrypt the vault: "
	if out, code := runAtTerminal(t, &setting, leftOverPhrase+"\n"+leftOverPhrase+"\n", "vault", "encrypt"); code != 0 {
		t.Fatalf("vault encrypt: exit %d, output %q", code, out)
	}
	out, code := runAtTerminal(t, c, leftOverPhrase+"\n", "vault", "unlock")
	pid, ok := unlockedVaultPID(out, c.bin)
	if code != 0 || !ok {
		t.Fatalf("vault unlock: exit %d, output %q", code, out)
	}
	t.Cleanup(func() {
		_, _, _ = c.run(t, "vault", "lock")
		for deadline := time.Now().Add(5 * time.Second); processAlive(pid); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				killProcess(pid)
				t.Errorf("the vault process %d did not end when it was locked", pid)
				return
			}
		}
		unregisterVaultProcess(pid)
	})
}

// The CLI and an MCP broker answer a call that needs a vault without a passphrase with vault-locked and the
// step that sets one. 'vault encrypt' at a terminal takes every secret over, and once the vault is unlocked
// both calls go through.
func TestVaultWithoutAPassphraseEndToEnd(t *testing.T) {
	acceptanceInParallel(t, "the acceptance run builds the binary")
	c, document := leftOverRunner(t)
	broker := startBroker(t, c)
	const call = `{"operation":"bookstack.pages.list","connection":"wiki"}`

	code, _, stderr := c.run(t, "invoke", "bookstack.pages.list")
	refused := broker.call(t, call, "invoke")
	if code != 1 || !refused.Result.IsError {
		t.Errorf("exit %d, MCP error %v, want both refused", code, refused.Result.IsError)
	}
	for name, text := range map[string]string{"CLI": stderr, "MCP": string(refused.Result.Structured)} {
		if !strings.Contains(text, "vault-locked") || !strings.Contains(text, "qconnect vault encrypt") ||
			strings.Contains(text, "vault unlock") {
			t.Errorf("%s = %q, want vault-locked with the step that sets the passphrase", name, text)
		}
	}
	if data, err := os.ReadFile(document); err != nil || !strings.Contains(string(data), leftOverSecret) {
		t.Fatalf("the vault changed before the passphrase was set: %v", err)
	}

	openLeftOverVault(t, c)
	if _, err := os.Stat(document); !os.IsNotExist(err) {
		t.Errorf("the plaintext document after vault encrypt: %v, want it gone", err)
	}
	if code, _, stderr := c.run(t, "invoke", "bookstack.pages.list"); code != 0 {
		t.Errorf("invoke after vault encrypt: exit %d, stderr %q", code, stderr)
	}
	if after := broker.call(t, call, "invoke"); after.Result.IsError {
		t.Errorf("MCP invoke after vault encrypt = %s", after.Result.Structured)
	}

	broker.stop(t)
	for _, canary := range []string{leftOverID, leftOverSecret, leftOverPhrase} {
		if strings.Contains(c.seen.String(), canary) {
			t.Errorf("a secret reached the output: %s", canary)
		}
	}
}
