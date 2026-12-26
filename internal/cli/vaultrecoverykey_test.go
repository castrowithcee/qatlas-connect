package cli

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

const recoveryPhrase = "s3cret-phrase"

// recoveryCLI is an encrypted vault with one secret whose recovery key is managed over the command line. seen
// collects everything the commands wrote apart from the terminal.
type recoveryCLI struct {
	t    *testing.T
	dir  string
	seen strings.Builder
}

func newRecoveryCLI(t *testing.T) *recoveryCLI {
	dir := vaultCredentialFixture(t)
	seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, recoveryPhrase)
	return &recoveryCLI{t: t, dir: dir}
}

// run runs args with the answers typed at the terminal and returns the exit code and stderr.
func (r *recoveryCLI) run(answers []string, args ...string) (int, string) {
	r.t.Helper()
	withVaultPassphrase(r.t, sequencedPassphrases(answers...))
	code, stdout, stderr := runWithInput(r.t, &Options{}, "", append(args, "--config", configIn(r.dir))...)
	r.seen.WriteString(stdout + stderr)
	return code, stderr
}

// create runs 'vault recovery-key create' and returns the key it showed in the question at the terminal.
func (r *recoveryCLI) create(args ...string) string {
	r.t.Helper()
	var shown []string
	withVaultConfirm(r.t, func(question string) (bool, error) { shown = append(shown, question); return true, nil })
	code, stderr := r.run([]string{recoveryPhrase}, append([]string{"vault", "recovery-key", "create"}, args...)...)
	if code != exitOK || len(shown) != 1 {
		r.t.Fatalf("create: exit code = %d, %d questions, stderr = %q", code, len(shown), stderr)
	}
	key := regexp.MustCompile(`(?m)^ {4}(\S+)$`).FindStringSubmatch(shown[0])
	if key == nil {
		r.t.Fatal("create: the question shows no key")
	}
	return key[1]
}

// kept fails if anything but the terminal got key: the output of a command, or a file below the configuration.
func (r *recoveryCLI) kept(key string) {
	r.t.Helper()
	if strings.Contains(r.seen.String(), key) {
		r.t.Error("the output of a command carries the recovery key")
	}
	_ = filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if data, _ := os.ReadFile(path); strings.Contains(string(data), key) {
				r.t.Errorf("%s carries the recovery key", path)
			}
			if strings.Contains(path, "backups") && strings.Contains(d.Name(), vault.RecoveryKeyFile) {
				r.t.Errorf("%s copies the key file of the recovery key", path)
			}
		}
		return nil
	})
}

// The recovery key is shown once at the terminal and sets a new passphrase. It reaches no output, machine format,
// log or backup, and only the key made last works.
func TestRecoveryKeyOverTheCommandLine(t *testing.T) {
	r := newRecoveryCLI(t)
	replaced := r.create()
	key := r.create("--output", "json")
	if code, _ := r.run(nil, "vault", "status", "--output", "json"); code != exitOK ||
		!strings.Contains(r.seen.String(), `"recovery_key":"present"`) {
		t.Errorf("status: exit code = %d, want the recovery key named as present", code)
	}

	before := vaultFiles(t, r.dir)
	code, stderr := r.run([]string{replaced, "new-phrase", "new-phrase"}, "vault", "passphrase", "--recovery-key")
	if code != exitUsage || !strings.Contains(stderr, "the recovery key does not unlock the vault") {
		t.Errorf("replaced key: exit code = %d, want a refusal", code)
	}
	if !maps.EqualFunc(before, vaultFiles(t, r.dir), func(a, b []byte) bool { return string(a) == string(b) }) {
		t.Error("replaced key: a file of the vault changed")
	}
	if code, _ = r.run([]string{key, "new-phrase", "new-phrase"}, "vault", "passphrase", "--recovery-key"); code != exitOK {
		t.Fatalf("passphrase --recovery-key: exit code = %d", code)
	}
	// A rename writes the invocation log and backs the vault's files up.
	if code, stderr = r.run([]string{"new-phrase"}, "config", "rename", "connection", "wiki", "wiki-main"); code != exitOK {
		t.Fatalf("rename: exit code = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "vault", "logs")); err != nil {
		t.Errorf("no log was written: %v", err)
	}
	r.kept(replaced)
	r.kept(key)

	if code, _ = r.run([]string{"new-phrase"}, "vault", "recovery-key", "remove"); code != exitOK {
		t.Fatalf("remove: exit code = %d", code)
	}
	if code, stderr = r.run([]string{key}, "vault", "passphrase", "--recovery-key"); code != exitUsage ||
		!strings.Contains(stderr, "the vault has no recovery key") {
		t.Errorf("removed key: exit code = %d, want a refusal", code)
	}
	value, found, _, err := vault.New(r.dir).Get("wiki-vault", "token-id", offeringPassphrase("new-phrase"))
	if err != nil || !found || value != canaryVault {
		t.Errorf("Get() = found %v, %v, want the secret kept", found, err)
	}
}

// Without a terminal and with --agent every command around the recovery key fails with admin-required, asks
// nothing and changes nothing.
func TestRecoveryKeyCommandsAreForAPerson(t *testing.T) {
	r := newRecoveryCLI(t)
	r.create()
	before := vaultFiles(t, r.dir)
	withVaultConfirm(t, func(string) (bool, error) { t.Error("a question was asked"); return true, nil })
	for _, args := range [][]string{
		{"vault", "recovery-key", "create"}, {"vault", "recovery-key", "remove"},
		{"vault", "passphrase", "--recovery-key"}, {"vault", "passphrase"},
	} {
		for _, agent := range []bool{false, true} {
			withInteractive(t, agent)
			if agent {
				args = append(args, "--agent")
			}
			withVaultPassphrase(t, func(string) (string, error) { t.Errorf("%v: asked", args); return recoveryPhrase, nil })
			code, stdout, stderr := runWithInput(t, &Options{}, "", append(args, "--config", configIn(r.dir))...)
			if code != exitUsage || stdout != "" || !strings.Contains(stderr, "admin-required") {
				t.Errorf("%v: exit code = %d, stdout = %q, stderr = %q, want admin-required", args, code, stdout, stderr)
			}
		}
	}
	if !maps.EqualFunc(before, vaultFiles(t, r.dir), func(a, b []byte) bool { return string(a) == string(b) }) {
		t.Error("a file of the vault changed")
	}
}

// A wrong passphrase names the recovery key where the vault has one, and only there.
func TestWrongPassphraseNamesTheRecoveryKey(t *testing.T) {
	r := newRecoveryCLI(t)
	const step = "qconnect vault passphrase --recovery-key"
	commands := [][]string{{"vault", "unlock"}, {"vault", "passphrase"}, {"vault", "recovery-key", "create"}, {"vault", "approve"}}
	for _, has := range []bool{false, true} {
		if has {
			r.create()
		}
		for _, args := range commands {
			code, stderr := r.run([]string{"wrong-phrase", "new-phrase", "new-phrase"}, args...)
			if code != exitUsage || strings.Contains(stderr, step) != has {
				t.Errorf("%v with a recovery key %v: exit code = %d, stderr = %q", args, has, code, stderr)
			}
		}
	}
}

// A vault the first secret makes at the terminal is told to lack a recovery key; storing the next one says nothing.
func TestTheFirstSecretNamesTheRecoveryKeyCommand(t *testing.T) {
	dir := vaultCredentialFixture(t)
	for _, step := range []struct {
		role string
		want bool
	}{{"token-id", true}, {"token-secret", false}} {
		withVaultPassphrase(t, offeringPassphrase(recoveryPhrase))
		code, stdout, stderr := runWithInput(t, &Options{}, canaryVault+"\n",
			"credential", "set", "wiki-vault", step.role, "--config", configIn(dir))
		if code != exitOK || stdout != "" || strings.Contains(stderr, "'qconnect vault recovery-key create'") != step.want {
			t.Errorf("%s: exit code = %d, stdout = %q, stderr = %q", step.role, code, stdout, stderr)
		}
	}
}

// A key the terminal could not show is reported, not printed elsewhere.
func TestARecoveryKeyThatCannotBeShownIsNotPrinted(t *testing.T) {
	r := newRecoveryCLI(t)
	var question string
	withVaultConfirm(t, func(q string) (bool, error) { question = q; return false, vault.ErrNoTerminal })
	code, stderr := r.run([]string{recoveryPhrase}, "vault", "recovery-key", "create")
	if code == exitOK || !strings.Contains(stderr, "could not be shown") {
		t.Errorf("exit code = %d, stderr = %q, want the failure named", code, stderr)
	}
	r.kept(regexp.MustCompile(`(?m)^ {4}(\S+)$`).FindStringSubmatch(question)[1])
}

// A recovery key typed as an argument is refused without being quoted.
func TestARecoveryKeyAsAnArgumentIsNotQuoted(t *testing.T) {
	r := newRecoveryCLI(t)
	key := r.create()
	for _, typed := range []string{key, strings.ToLower(key)} {
		for _, args := range [][]string{
			{"vault", "passphrase", "--recovery-key=" + typed}, {"vault", "passphrase", "--recovery-key", typed},
			{"vault", "recovery-key", typed}, {"vault", "recovery-key", "remove", typed}, {"vault", typed},
		} {
			code, stdout, stderr := runWithInput(t, &Options{}, "", append(args, "--config", configIn(r.dir))...)
			if code != exitUsage || strings.Contains(stdout+stderr, typed) {
				t.Errorf("%v: exit code = %d, quoted %v, want a refusal without the key", args[:2], code,
					strings.Contains(stdout+stderr, typed))
			}
		}
	}
}
