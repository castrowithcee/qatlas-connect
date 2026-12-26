package cli

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const nextPhrase = "synthetic-next-phrase"

// startOver runs 'vault start-over' for dir and returns the exit code, stdout and stderr.
func startOver(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	return runWithInput(t, &Options{}, "", append([]string{"vault", "start-over", "--config", configIn(dir)}, args...)...)
}

// unchangedFrom fails unless the vault and the configuration in dir are what the returned function's caller saw.
func unchangedFrom(t *testing.T, dir string) func() {
	t.Helper()
	read := func() map[string]string {
		out := map[string]string{}
		for name, data := range vaultFiles(t, dir) {
			if filepath.Ext(name) != ".lock" {
				out[name] = string(data)
			}
		}
		cfg, err := os.ReadFile(configIn(dir))
		if err != nil {
			t.Fatal(err)
		}
		out["config.yaml"] = string(cfg)
		return out
	}
	before := read()
	return func() {
		t.Helper()
		if !maps.Equal(read(), before) || len(vault.New(dir).EarlierVaults()) != 0 {
			t.Error("the vault or the configuration changed")
		}
	}
}

// The command says what is lost, takes the new passphrase twice, and names the folder of the old vault, the
// credentials without a secret, and the way to a recovery key.
func TestVaultStartOver(t *testing.T) {
	dir := vaultCredentialFixture(t)
	approveConnections(t, dir, seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase))
	cfg, err := os.ReadFile(configIn(dir))
	if err != nil {
		t.Fatal(err)
	}
	var question string
	withVaultConfirm(t, func(q string) (bool, error) { question = q; return true, nil })
	withVaultPassphrase(t, sequencedPassphrases(nextPhrase, nextPhrase))
	code, stdout, stderr := startOver(t, dir)
	if code != exitOK {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"every password and key in the vault", "agent tokens", "vault settings", "services and connections",
		"'qconnect vault passphrase\n--recovery-key'", "[y/N]"} {
		if !strings.Contains(question, want) {
			t.Errorf("the question does not say %q:\n%s", want, question)
		}
	}
	folders := vault.New(dir).EarlierVaults()
	if len(folders) != 1 {
		t.Fatalf("EarlierVaults() = %v, want one folder", folders)
	}
	for _, want := range []string{folders[0], "1 credential needs a secret again: wiki-vault", "'qconnect config import <file>'"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want %q", stdout, want)
		}
	}
	if !strings.Contains(stderr, "'qconnect vault recovery-key create'") {
		t.Errorf("stderr = %q, want the recovery key named", stderr)
	}
	if after, err := os.ReadFile(configIn(dir)); err != nil || string(after) != string(cfg) {
		t.Errorf("the configuration changed: %v", err)
	}
	value, found, _, err := vault.New(dir).Get("wiki-vault", "token-id", offeringPassphrase(nextPhrase))
	if err != nil || found || value != "" {
		t.Errorf("Get() from the new vault = found %v, %v, want nothing", found, err)
	}
}

// An answer of no, an empty passphrase and two that differ change nothing.
func TestVaultStartOverStopsWithoutAnAnswer(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase)
	unchanged := unchangedFrom(t, dir)
	for name, tt := range map[string]struct {
		yes     bool
		answers []string
		code    int
		says    string
	}{
		"no":                 {false, nil, exitOK, "nothing was changed"},
		"empty passphrase":   {true, []string{""}, exitUsage, "must not be empty"},
		"other passphrase":   {true, []string{nextPhrase, "synthetic-other"}, exitUsage, "did not match"},
		"terminal is gone":   {true, nil, exitUsage, "admin-required"},
		"gone at the repeat": {true, []string{nextPhrase}, exitUsage, "admin-required"},
	} {
		withVaultConfirm(t, confirming(tt.yes))
		withVaultPassphrase(t, sequencedPassphrases(tt.answers...))
		if code, stdout, stderr := startOver(t, dir); code != tt.code || !strings.Contains(stdout+stderr, tt.says) {
			t.Errorf("%s: exit code = %d, stdout = %q, stderr = %q, want %q", name, code, stdout, stderr, tt.says)
		}
		unchanged()
	}
}

// Nobody but a person at a terminal starts over, whatever flag is given.
func TestVaultStartOverIsForAPerson(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase)
	unchanged := unchangedFrom(t, dir)
	withVaultConfirm(t, func(string) (bool, error) { t.Error("a question was asked"); return true, nil })
	withVaultPassphrase(t, func(string) (string, error) { t.Error("a passphrase was asked for"); return nextPhrase, nil })
	refused := func(name string, args ...string) {
		t.Helper()
		if code, stdout, stderr := startOver(t, dir, args...); code != exitUsage || stdout != "" || !strings.Contains(stderr, "admin-required") {
			t.Errorf("%s %v: exit code = %d, stdout = %q, stderr = %q, want admin-required", name, args, code, stdout, stderr)
		}
		unchanged()
	}
	for _, flags := range [][]string{nil, {"--yes"}, {"--confirm"}, {"--yes", "--confirm"}} {
		withInteractive(t, true)
		refused("agent", append([]string{"--agent"}, flags...)...)
		if flags != nil {
			refused("terminal", flags...)
		}
		withInteractive(t, false)
		refused("no terminal", flags...)
	}
	withInteractive(t, true)
	t.Setenv(vault.AgentTokenEnv, "synthetic-agent-token")
	refused("agent token")
}

// Without an encrypted vault the command names the way there is and asks nothing.
func TestVaultStartOverWithoutAnEncryptedVault(t *testing.T) {
	withVaultConfirm(t, func(string) (bool, error) { t.Error("a question was asked"); return true, nil })
	plain := vaultCredentialFixture(t)
	vaulttest.Unencrypted(t, plain, vaulttest.Secret{Credential: "wiki-vault", Role: "token-id", Value: canaryVault})
	for dir, want := range map[string]string{plain: "has no passphrase, so nothing is lost", vaultCredentialFixture(t): "there is no vault"} {
		files := filesIn(t, dir)
		code, _, stderr := startOver(t, dir)
		if code != exitUsage || !strings.Contains(stderr, want) || !strings.Contains(stderr, "'qconnect vault encrypt'") {
			t.Errorf("exit code = %d, stderr = %q, want %q", code, stderr, want)
		}
		if after := filesIn(t, dir); len(after) != len(files) {
			t.Errorf("files = %v, want %v", after, files)
		}
	}
}

// Wherever the passphrase or the recovery key is missing, the message names the last way out.
func TestALostPassphraseNamesStartOver(t *testing.T) {
	r := newRecoveryCLI(t)
	const step = "'qconnect vault start-over'"
	for _, has := range []bool{false, true} {
		if has {
			r.create()
		}
		for _, args := range [][]string{{"vault", "unlock"}, {"vault", "passphrase"}, {"vault", "approve"}, {"vault", "passphrase", "--recovery-key"}} {
			code, stderr := r.run([]string{"wrong-phrase", nextPhrase, nextPhrase}, args...)
			if code != exitUsage || !strings.Contains(stderr, step) {
				t.Errorf("%v with a recovery key %v: exit code = %d, stderr = %q, want %s", args, has, code, stderr, step)
			}
		}
	}
	for _, args := range [][]string{{"help", "vault"}, {"vault", "passphrase", "--help"}} {
		if code, stdout, _ := runWithInput(t, &Options{}, "", args...); code != exitOK || !strings.Contains(stdout, "start-over'") {
			t.Errorf("%v does not name start-over", args)
		}
	}
}

// No command makes the new vault past an interrupted start over, which alone tells what became of the earlier one.
func TestNoCommandMakesAVaultPastAnInterruptedStartOver(t *testing.T) {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase)
	plainCopyBeside(t, dir)
	at := vault.New(dir).Dir()
	part := filepath.Join(at, ".earlier.part")
	if err := os.Mkdir(part, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"recipient", "secrets.age", "key.age"} {
		if err := os.Rename(filepath.Join(at, name), filepath.Join(part, name)); err != nil {
			t.Fatal(err)
		}
	}
	unchanged := unchangedFrom(t, dir)
	withInteractive(t, true)
	withVaultPassphrase(t, func(string) (string, error) { t.Error("a passphrase was asked for"); return nextPhrase, nil })
	secrets := secret.NewWith(os.Getenv, secret.NewMemoryStore(), secret.NewFile(filepath.Join(dir, secret.FileName)),
		&redact.Redactor{}).WithVault(vault.New(dir), nil)
	for _, args := range [][]string{{"vault", "encrypt"}, {"credential", "set", "wiki-vault", "token-id"}} {
		opts := &Options{Secrets: secrets}
		code, _, stderr := runWithInput(t, opts, "synthetic-first\n", append(args, "--config", configIn(dir))...)
		if code == exitOK || !strings.Contains(stderr, "'qconnect vault start-over'") {
			t.Errorf("%v: exit code = %d, stderr = %q, want the way on", args, code, stderr)
		}
		unchanged()
	}
	if _, err := offerVaultPassphrase(vault.New(dir))("passphrase: "); !errors.Is(err, vault.ErrStartOverInterrupted) {
		t.Errorf("offerVaultPassphrase() = %v", err)
	}
}
