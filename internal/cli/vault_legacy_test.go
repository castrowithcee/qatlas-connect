package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// A secret that only sits in credentials.yaml is not resolved, even with allow_plaintext on, and 'vault
// migrate' carries it over, whatever the switch says.
func TestVaultMigrateTakesOverWhatIsNeverResolved(t *testing.T) {
	for _, allow := range []bool{true, false} {
		dir := migrationFixture(t)
		writeLegacyCredentials(t, dir, allow)
		store := secret.NewMemoryStore()

		_, stdout, _ := runWithInput(t, migrateOptions(t, dir, store), "",
			"config", "validate", "--secrets", "--config", configIn(dir), "--output", "json")
		if !strings.Contains(stdout, "missing") || strings.Contains(stdout, "plaintext file") {
			t.Errorf("allow %t: sources = %q, want every role missing", allow, stdout)
		}

		withVaultPassphrase(t, func(string) (string, error) { return "", nil })
		withVaultConfirm(t, confirming(true))
		code, stdout, stderr := runWithInput(t, migrateOptions(t, dir, store), "",
			"vault", "migrate", "--config", configIn(dir))
		if code != exitOK {
			t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitOK, stderr)
		}
		if !strings.Contains(stdout, "migrated 2 entries") {
			t.Errorf("stdout = %q, want both entries migrated", stdout)
		}
	}
}

// 'vault status' and 'config validate --secrets' both name 'vault migrate' while credentials.yaml holds
// entries, and neither does for a file without one.
func TestVaultStatusAndConfigValidateNameMigrate(t *testing.T) {
	dir := migrationFixture(t)
	writeLegacyCredentials(t, dir, true)
	opts := migrateOptions(t, dir, secret.NewMemoryStore())
	named := func() (status, validate bool) {
		_, stdout, stderr := runWithInput(t, opts, "", "vault", "status", "--config", configIn(dir), "--output", "json")
		if stderr != "" {
			t.Fatalf("vault status stderr = %q", stderr)
		}
		_, _, stderr = runWithInput(t, opts, "", "config", "validate", "--secrets", "--config", configIn(dir))
		return strings.Contains(stdout, "vault migrate"), strings.Contains(stderr, "vault migrate")
	}

	if status, validate := named(); !status || !validate {
		t.Errorf("named = status %t, validate %t, want both", status, validate)
	}
	if err := os.WriteFile(filepath.Join(dir, "credentials.yaml"), []byte("version: 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, validate := named(); status || validate {
		t.Errorf("named without an entry = status %t, validate %t, want neither", status, validate)
	}
}
