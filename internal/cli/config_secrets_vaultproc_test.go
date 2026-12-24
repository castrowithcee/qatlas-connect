package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Lines of the report of echoConfig.
const (
	keptToken = "kept|kept|token|vault|environment variable (not set)\n"
	notSecond = "kept|kept|second|not set|environment variable (not set), vault (no entry)\n"
)

var sourceReports = map[string]struct {
	prepare func(t *testing.T, f *echoFixture)
	want    []string
}{
	"approved": {func(*testing.T, *echoFixture) {}, []string{keptToken, notSecond,
		"ring|ring|token|missing|environment variable (not set), credential store (switched off)\n"}},
	"every role": {func(t *testing.T, f *echoFixture) {
		if err := f.vault.Set("kept", "second", canaryShared, nil); err != nil {
			t.Fatal(err)
		}
	}, []string{keptToken, "kept|kept|second|vault|environment variable (not set)\n"}},
	"variable": {func(t *testing.T, _ *echoFixture) {
		t.Setenv("QCONNECT_KEPT_TOKEN", callerCanary)
		t.Setenv("ECHO_TEST_TOKEN", callerCanary)
	}, []string{"kept|kept|token|environment variable|\n", notSecond, "environment|environment|token|environment variable|\n"}},
	"no entry": {func(t *testing.T, f *echoFixture) {
		if removed, err := f.vault.Delete("kept", "token", nil); err != nil || !removed {
			t.Fatalf("Delete() = %t, %v", removed, err)
		}
	}, []string{"kept|kept|token|missing|environment variable (not set), vault (no entry)\n"}},
	"changed connection": {func(t *testing.T, f *echoFixture) {
		data, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatal(err)
		}
		moved := strings.Replace(string(data), "https://echo.example.invalid", "https://moved.example.invalid", 1)
		if err := os.WriteFile(f.path, []byte(moved), 0o600); err != nil {
			t.Fatal(err)
		}
	}, []string{"kept|kept|token|missing|connection kept is not approved", "kept|kept|second|missing|connection kept is not approved"}},
}

// The source report of a vault its process holds names the same sources, with the same codes and texts, as that of a
// vault unlocked in the command itself, and takes no secret from the process.
func TestConfigValidateSecretsTakesNoSecretFromTheVaultProcess(t *testing.T) {
	for name, test := range sourceReports {
		t.Run(name, func(t *testing.T) {
			f := newEchoFixture(t)
			test.prepare(t, f)
			report := func(secrets *secret.Resolver) string {
				code, stdout, stderr := runOptions(t, f.registry, &Options{Redactor: &redact.Redactor{}, Secrets: secrets},
					"config", "validate", "--secrets", "--agent", "--config", f.path)
				for _, value := range []string{canaryVault, canaryShared, callerCanary} {
					if strings.Contains(stdout+stderr, value) {
						t.Errorf("the report holds a secret: %q, %q", stdout, stderr)
					}
				}
				if code != exitOK {
					t.Errorf("exit %d, %q", code, stderr)
				}
				return stdout
			}
			got := report(nil)
			for _, want := range test.want {
				if !strings.Contains(got, want) {
					t.Errorf("the report is\n%s\nwant it to hold %q", got, want)
				}
			}
			unlocked, err := secret.New(filepath.Dir(f.path), &redact.Redactor{})
			if err != nil {
				t.Fatal(err)
			}
			if own := report(unlocked.WithVault(f.vault, nil)); own != got {
				t.Errorf("the report is\n%s\nand with a vault unlocked in the command\n%s", got, own)
			}
		})
	}
}

// Without a vault process the report asks for the passphrase, and without one says for each role that the vault is locked.
func TestConfigValidateSecretsOfALockedVault(t *testing.T) {
	f := newEchoFixture(t)
	if err := f.client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), f.client)
	dir := filepath.Dir(f.path)
	for _, test := range []struct {
		ask  vault.PassphraseFunc
		want []string
	}{
		{func(string) (string, error) { return "", vault.ErrNoTerminal }, []string{
			"kept|kept|token|missing|the vault holding the secret of kept.token is locked",
			"kept|kept|second|missing|the vault holding the secret of kept.second is locked"}},
		{offeringPassphrase("s3cret-phrase"), []string{keptToken, notSecond}},
	} {
		secrets, err := secret.New(dir, &redact.Redactor{})
		if err != nil {
			t.Fatal(err)
		}
		code, stdout, stderr := runOptions(t, f.registry, &Options{Redactor: &redact.Redactor{},
			Secrets: secrets.WithVault(vault.New(dir), test.ask)}, "config", "validate", "--secrets", "--agent", "--config", f.path)
		for _, want := range test.want {
			if code != exitOK || !strings.Contains(stdout, want) {
				t.Errorf("exit %d, %s%s\nwant %q", code, stdout, stderr, want)
			}
		}
	}
}
