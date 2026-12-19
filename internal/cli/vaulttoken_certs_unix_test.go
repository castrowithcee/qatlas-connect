//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// An agent token approves nothing that trusts other certificates than its model: certificates added to the
// service of an approved connection, by whatever means, leave every connection of the service open, the
// model included, and the vault process keeps refusing them.
func TestAgentTokenCannotApproveACertificateChange(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	value := createAgentToken(t, dir, "kunde-a", "wiki")
	_, client := serveVaultInProcessWith(t, dir, vaultproc.ServerOptions{Tokens: true, KeepLog: true,
		RetentionDays: 90})

	certs := certificatePEM(t)
	var indented strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(certs), "\n") {
		indented.WriteString("      " + line + "\n")
	}
	config, _ := os.ReadFile(configIn(dir))
	withAgent := strings.Replace(string(config), "defaults:", "  wiki-agent:\n    service: wiki\n"+
		"    credential: wiki-vault\ndefaults:", 1)
	edited := strings.Replace(withAgent, "    base_url: https://wiki.example.invalid\n",
		"    base_url: https://wiki.example.invalid\n    ca_certificates: |\n"+indented.String(), 1)
	if edited == withAgent {
		t.Fatal("the fixture has no service to give certificates")
	}
	if err := os.WriteFile(configIn(dir), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	withInteractive(t, false)
	original := lookupAgentToken
	lookupAgentToken = func() (string, string, error) { return value, vault.AgentTokenEnv, nil }
	t.Cleanup(func() { lookupAgentToken = original })

	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	if code != exitUsage || strings.Contains(stdout, "approved") || !strings.Contains(stderr, "admin-required") ||
		!strings.Contains(stderr, "wiki-agent") {
		t.Errorf("approve: exit %d, stdout %q, stderr %q, want the certificate change left open", code, stdout, stderr)
	}
	for _, name := range []string{"wiki", "wiki-agent"} {
		if err := client.Check(context.Background(), connectionScope(t, dir, name)); !errors.Is(err, vault.ErrApprovalRequired) {
			t.Errorf("Check(%s) = %v, want it still open", name, err)
		}
	}
}
