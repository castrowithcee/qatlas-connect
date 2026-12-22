//go:build linux || darwin

package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The connection reads its own credential from the environment, so only the released forward credential
// depends on the vault.
const forwardOwnEnv = `type: env
    values:
      api-key: FLOWS_API_KEY`

const forwardVaultConfig = `
version: 4
services:
  flows:
    provider: n8n
    base_url: https://flows.example.invalid
credentials:
  flows-own:
    OWN
  shared:
    type: vault
    forward: true
    fields: [user]
connections:
  flows:
    service: flows
    credential: flows-own
    tools: [n8n.credentials.create]
    forward_secrets: [shared]
`

// forwardVaultFixture writes the configuration with own as the connection's credential and approves what can
// be approved, then lets every command of the test run with the vault locked and no terminal.
func forwardVaultFixture(t *testing.T, own string) string {
	t.Helper()
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	t.Setenv("FLOWS_API_KEY", "synthetic-api-key")
	dir := t.TempDir()
	body := strings.Replace(forwardVaultConfig, "OWN", own, 1)
	if err := os.WriteFile(configIn(dir), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	v := seedEncryptedVault(t, dir, "shared", "user", canaryVault, "s3cret-phrase")
	if err := v.Set("flows-own", "api-key", "own-"+canaryVault, nil); err != nil {
		t.Fatal(err)
	}
	approveConnections(t, dir, v)
	withInteractive(t, false)
	withVaultPassphrase(t, func(string) (string, error) {
		t.Errorf("the passphrase was asked for")
		return "", vault.ErrNoTerminal
	})
	original := vaultProcessSupported
	vaultProcessSupported = true
	t.Cleanup(func() { vaultProcessSupported = original })
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	return dir
}

// discoveryOutputs returns what 'connections' and 'describe' answer over the command and over MCP.
func discoveryOutputs(t *testing.T, dir string) map[string]string {
	t.Helper()
	outputs := map[string]string{}
	for _, args := range [][]string{{"connections"}, {"connections", "n8n"}, {"describe", "n8n.credentials.create"}} {
		code, stdout, stderr := runWithInput(t, &Options{}, "",
			append(args, "--config", configIn(dir), "--output", "json")...)
		if code != exitOK {
			t.Fatalf("%v: exit %d, stderr %q", args, code, stderr)
		}
		outputs[strings.Join(args, " ")] = stdout
	}
	call := func(id, name, arguments string) string {
		return `{"jsonrpc":"2.0","id":"` + id + `","method":"tools/call","params":{` + mcpTestMeta +
			`,"name":"` + name + `","arguments":` + arguments + "}}\n"
	}
	responses, _ := runMCPWithOptions(t, sharedRegistry(),
		call("list", "search", `{"list":"connections"}`)+
			call("describe", "describe", `{"operation":"n8n.credentials.create"}`),
		&Options{Config: configIn(dir), Redactor: &redact.Redactor{}})
	for _, id := range []string{"list", "describe"} {
		outputs["MCP "+id] = string(toolResultFrom(t, responses[`"`+id+`"`]).Structured)
	}
	return outputs
}

// Discovery names a released forward credential unusable while the vault cannot deliver it, over the command
// and over MCP, and asks for no passphrase to find out.
func TestDiscoveryShowsTheUnusableForwardSecret(t *testing.T) {
	t.Run("locked, own credential from the environment", func(t *testing.T) {
		for surface, out := range discoveryOutputs(t, forwardVaultFixture(t, forwardOwnEnv)) {
			if !strings.Contains(out, `"name":"shared","fields":["user"],"unusable":"vault-locked"`) ||
				strings.Contains(out, canaryVault) {
				t.Errorf("%s: %s", surface, out)
			}
		}
	})
	t.Run("unlocked and approved", func(t *testing.T) {
		dir := forwardVaultFixture(t, "type: vault")
		serveVaultInProcess(t, dir)
		for surface, out := range discoveryOutputs(t, dir) {
			if !strings.Contains(out, `"name":"shared"`) || strings.Contains(out, "unusable") ||
				strings.Contains(out, canaryVault) {
				t.Errorf("%s: %s", surface, out)
			}
		}
	})
}
