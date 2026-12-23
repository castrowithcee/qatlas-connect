package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

func TestConfigImportPlanNamesStoredSecrets(t *testing.T) {
	withInteractive(t, true)
	file := exportAll(t, transferSource(t))
	target := transferTarget(t)
	if err := vault.New(vaulttest.Unencrypted(t, target)).Set("wiki-vault", "token-id", canaryVault, nil); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runTransfer(t, target, "config", "import", file, "--dry-run")
	if code != exitOK || !strings.Contains(stdout, "takes over the secret already stored here: wiki-vault") ||
		strings.Contains(stdout, "without secret") || strings.Contains(stdout, canaryVault) {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr = runTransfer(t, target, "config", "import", file, "--dry-run", "--output", "json")
	var doc importDocument
	if code != exitOK || json.Unmarshal([]byte(stdout), &doc) != nil ||
		!slices.Equal(doc.CredentialsTakeStoredSecret, []string{"wiki-vault"}) ||
		len(doc.CredentialsWithoutSecret) != 0 || doc.CredentialsSecretUnchecked == nil {
		t.Errorf("json: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
