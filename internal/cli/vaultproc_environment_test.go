//go:build linux || darwin || windows

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// foreignVariables are variables a starter could use to steer a vault process.
func foreignVariables() []string {
	return []string{"HTTPS_PROXY=http://127.0.0.1:1", "SSL_CERT_FILE=foreign.pem", "ANY_VARIABLE=foreign"}
}

// foreignIn returns the foreignVariables in the environment a vault process wrote to path (see environDirEnv).
func foreignIn(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	env := strings.Split(string(data), "\n")
	if len(env) < 3 {
		t.Fatalf("the vault process wrote %q, want its environment", data)
	}
	var found []string
	for _, entry := range foreignVariables() {
		if slices.Contains(env, entry) {
			found = append(found, entry)
		}
	}
	return found
}

// 'vault unlock' run with foreign variables starts a vault process that works without them.
func TestVaultUnlockStartsTheProcessWithTheFixedEnvironment(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	withVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	environs := t.TempDir()
	t.Setenv(environDirEnv, environs)
	for _, entry := range foreignVariables() {
		name, value, _ := strings.Cut(entry, "=")
		t.Setenv(name, value)
	}

	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "unlock", "--config", configIn(dir))

	if code != exitOK {
		t.Fatalf("unlock: exit code = %d (stdout: %s, stderr: %s)", code, stdout, stderr)
	}
	entries, err := os.ReadDir(environs)
	if err != nil || len(entries) != 1 {
		t.Fatalf("%d vault processes wrote their environment, %v, want 1", len(entries), err)
	}
	if foreign := foreignIn(t, filepath.Join(environs, entries[0].Name())); len(foreign) != 0 {
		t.Errorf("the vault process kept %v", foreign)
	}
}
