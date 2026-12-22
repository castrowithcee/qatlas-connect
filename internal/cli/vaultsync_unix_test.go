//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// serveVaultInProcess serves the encrypted vault of the fixture in dir from this test process, the way
// 'qconnect vault unlock' hands it to a vault process, and lets every command of the test reach it.
func serveVaultInProcess(t *testing.T, dir string) (*vaultproc.Server, *vaultproc.Client) {
	t.Helper()
	return serveVaultInProcessWith(t, dir, vaultproc.ServerOptions{})
}

// serveVaultInProcessWith is serveVaultInProcess for a server with opts.
func serveVaultInProcessWith(t *testing.T, dir string, opts vaultproc.ServerOptions) (*vaultproc.Server, *vaultproc.Client) {
	t.Helper()
	original := vaultProcessSupported
	vaultProcessSupported = true
	t.Cleanup(func() { vaultProcessSupported = original })
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))

	v := vault.New(dir)
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() = %v", err)
	}
	client, err := vaultProcessClient(v)
	if err != nil {
		t.Fatalf("vaultProcessClient() = %v", err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, opts)
	if err != nil {
		t.Fatalf("NewServer() = %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, client
}

// serveRefusingVaultProcess listens at the channel of the vault in dir as a vault process does once an update
// replaced its program, refusing every client. It stands in the test's own process.
func serveRefusingVaultProcess(t *testing.T, dir string) {
	t.Helper()
	original := vaultProcessSupported
	vaultProcessSupported = true
	t.Cleanup(func() { vaultProcessSupported = original })
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	vaultproctest.Refuse(t, vault.New(dir).Dir())
}

// 'credential set' and 'credential delete' hand what they wrote to the vault process that holds the
// vault unlocked, so it answers with what the vault holds.
func TestCredentialChangesReachTheVaultProcess(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	_, client := serveVaultInProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	ctx := context.Background()

	code, stdout, stderr := runWithInput(t, &Options{}, "changed-"+canaryVault+"\n",
		"credential", "set", "wiki-vault", "token-id", "--config", configIn(dir))
	if code != exitOK || stdout != "" || stderr != "" {
		t.Fatalf("set: exit code = %d, stdout = %q, stderr = %q, want a silent success", code, stdout, stderr)
	}
	if value, found, err := client.Get(ctx, "wiki-vault", "token-id", connectionScope(t, dir, "wiki")); err != nil || !found || value != "changed-"+canaryVault {
		t.Fatalf("Get() after set = %q, %v, %v, want the new secret", value, found, err)
	}

	code, stdout, stderr = runWithInput(t, &Options{}, "", "credential", "delete", "wiki-vault", "token-id", "--yes", "--confirm",
		"--config", configIn(dir))
	if code != exitOK || stdout != "" || stderr != "" {
		t.Fatalf("delete: exit code = %d, stdout = %q, stderr = %q, want a silent success", code, stdout, stderr)
	}
	if _, found, err := client.Get(ctx, "wiki-vault", "token-id", connectionScope(t, dir, "wiki")); err != nil || found {
		t.Fatalf("Get() after delete = %v, %v, want nothing", found, err)
	}
}

// 'vault approve' hands what it approved to the vault process that holds the vault unlocked, at once: a
// connection changed by hand after the process started is refused until 'vault approve' releases it, and
// the running process itself checks the change right afterwards, without being restarted.
func TestVaultApproveSyncsARunningVaultProcess(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	_, client := serveVaultInProcess(t, dir)
	ctx := context.Background()
	scope := connectionScope(t, dir, "wiki")
	if err := client.Check(ctx, scope); err != nil {
		t.Fatalf("Check() before the change = %v, want the connection approved as it was started", err)
	}

	edited := strings.Replace(vaultCredentialConfig, "https://wiki.example.invalid", "https://moved.example.invalid", 1)
	if err := os.WriteFile(configIn(dir), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := connectionScope(t, dir, "wiki")
	if err := client.Check(ctx, changed); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("Check() after the change = %v, want ErrApprovalRequired", err)
	}

	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "approve", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "approved 1 connection: wiki") {
		t.Fatalf("vault approve: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	if err := client.Check(ctx, changed); err != nil {
		t.Errorf("Check() after approve = %v, want the running vault process to check with the new approval", err)
	}
}

// A vault process that refuses the update keeps what it held, and the command says so without taking back
// what it stored.
func TestCredentialSetWarnsWhenTheVaultProcessRefuses(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	serveRefusingVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	code, _, stderr := runWithInput(t, &Options{}, "changed-"+canaryVault+"\n",
		"credential", "set", "wiki-vault", "token-id", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stderr, "qconnect: warning: the vault holds the change") ||
		!strings.Contains(stderr, "kill "+strconv.Itoa(os.Getpid())) || strings.Contains(stderr, canaryVault) {
		t.Fatalf("set: exit code = %d, stderr = %q, want a warning naming the process", code, stderr)
	}
	got, found, _, err := vault.New(dir).Get("wiki-vault", "token-id", offeringPassphrase("s3cret-phrase"))
	if err != nil || !found || got != "changed-"+canaryVault {
		t.Fatalf("the vault holds %q, %v, %v, want the stored secret kept", got, found, err)
	}
}

// The warning of a refused vault process goes through the redaction like every other message of the
// command: a registered value inside it never reaches standard error, and the prefix stays.
func TestCredentialSetRedactsTheVaultProcessWarning(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	serveRefusingVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	opts := &Options{Redactor: &redact.Redactor{}}
	opts.Redactor.Add("could not take it and still answers")
	code, _, stderr := runWithInput(t, opts, "changed-"+canaryVault+"\n",
		"credential", "set", "wiki-vault", "token-id", "--config", configIn(dir))
	if code != exitOK || !strings.HasPrefix(stderr, "qconnect: warning: the vault holds the change") ||
		strings.Contains(stderr, "could not take it and still answers") || !strings.Contains(stderr, redact.Marker) {
		t.Fatalf("set: exit code = %d, stderr = %q, want the warning redacted", code, stderr)
	}
}

// 'qconnect connections' names a vault connection unusable exactly while the vault is locked, and asks for
// no passphrase to find out.
func TestConnectionsShowTheLockedVault(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	withInteractive(t, false)
	withVaultPassphrase(t, func(string) (string, error) {
		t.Errorf("the passphrase was asked for")
		return "", vault.ErrNoTerminal
	})
	original := vaultProcessSupported
	vaultProcessSupported = true
	t.Cleanup(func() { vaultProcessSupported = original })
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))

	code, stdout, stderr := runWithInput(t, &Options{}, "", "connections", "--config", configIn(dir), "--output", "json")
	if code != exitOK || !strings.Contains(stdout, `"unusable":"vault-locked"`) {
		t.Fatalf("connections while locked: exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	code, stdout, _ = runWithInput(t, &Options{}, "", "connections", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "unusable") || !strings.Contains(stdout, "vault-locked") {
		t.Fatalf("connections as TOON while locked: exit code = %d, stdout = %q", code, stdout)
	}

	serveVaultInProcess(t, dir)
	code, stdout, stderr = runWithInput(t, &Options{}, "", "connections", "--config", configIn(dir), "--output", "json")
	if code != exitOK || strings.Contains(stdout, "unusable") {
		t.Fatalf("connections while unlocked: exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

// 'vault passphrase' and 'vault decrypt' lock a running vault process before they touch the vault, and say
// so; without one they say nothing about it.
func TestRekeyingLocksTheVaultProcess(t *testing.T) {
	for _, tt := range []struct {
		args []string
		ask  vault.PassphraseFunc
		want string
	}{
		{[]string{"vault", "passphrase"}, sequencedPassphrases("s3cret-phrase", "new-phrase", "new-phrase"),
			"qconnect: the vault process was locked before the passphrase changed; run 'qconnect vault unlock'"},
		{[]string{"vault", "decrypt", "--confirm"}, sequencedPassphrases("s3cret-phrase"),
			"qconnect: the vault process was locked before the vault was decrypted"},
	} {
		dir := encryptedVaultFixture(t, "")
		_, client := serveVaultInProcess(t, dir)
		withVaultPassphrase(t, tt.ask)

		code, _, stderr := runWithInput(t, &Options{}, "", append(tt.args, "--config", configIn(dir))...)
		if code != exitOK || !strings.Contains(stderr, tt.want) {
			t.Fatalf("%v: exit code = %d, stderr = %q, want %q", tt.args, code, stderr, tt.want)
		}
		if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
			t.Fatalf("%v: Status() afterwards = %v, want the process locked", tt.args, err)
		}

		// A second run finds no process and says nothing about one.
		if tt.args[1] == "passphrase" {
			withVaultPassphrase(t, sequencedPassphrases("new-phrase", "third-phrase", "third-phrase"))
			code, _, stderr = runWithInput(t, &Options{}, "", append(tt.args, "--config", configIn(dir))...)
			if code != exitOK || strings.Contains(stderr, "vault process") {
				t.Fatalf("%v without a process: exit code = %d, stderr = %q", tt.args, code, stderr)
			}
		}
	}
}

// 'qconnect update' locks a running vault process right before it replaces the program, which the process
// would no longer serve, and says how to unlock again; a process that cannot be locked does not stop the
// update, and the warning names it.
func TestUpdateLocksTheVaultProcess(t *testing.T) {
	for _, refuse := range []bool{false, true} {
		dir := encryptedVaultFixture(t, "")
		var client *vaultproc.Client
		if refuse {
			serveRefusingVaultProcess(t, dir)
			client, _ = vaultProcessClient(vault.New(dir))
		} else {
			_, client = serveVaultInProcess(t, dir)
		}
		executable := installedProgram(t)
		updater := releaseUpdater(t, executable, func() {
			// Right before the replacement the process is locked already, or refused to be.
			if _, err := client.Status(context.Background()); refuse == errors.Is(err, vaultproc.ErrNotRunning) {
				t.Errorf("refuse=%v: Status() before the replacement = %v", refuse, err)
			}
			if data, _ := os.ReadFile(executable); string(data) != "old-program" {
				t.Errorf("the program was replaced before the vault process was locked")
			}
		})

		code, stdout, stderr := runWithInput(t, &Options{Updater: updater}, "", "update", "--yes", "--confirm", "--config", configIn(dir),
			"--output", "json")
		if code != exitOK || !strings.Contains(stdout, `"updated":true`) {
			t.Fatalf("refuse=%v: exit code = %d, stdout = %q, stderr = %q", refuse, code, stdout, stderr)
		}
		want := "qconnect: the vault process did not hand the vault over and locked itself; run 'qconnect vault unlock' to " +
			"unlock the vault again\n"
		if refuse {
			want = "qconnect: warning: the vault process could not be locked"
		}
		if !strings.HasPrefix(stderr, want) || (refuse && !strings.Contains(stderr, "kill "+strconv.Itoa(os.Getpid()))) {
			t.Fatalf("refuse=%v: stderr = %q, want %q", refuse, stderr, want)
		}
		if data, _ := os.ReadFile(executable); string(data) != newProgram {
			t.Fatalf("refuse=%v: the program was not replaced", refuse)
		}
	}

	// Without a vault process nothing is said about one.
	dir := encryptedVaultFixture(t, "")
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	updater := releaseUpdater(t, installedProgram(t), func() {})
	code, _, stderr := runWithInput(t, &Options{Updater: updater}, "", "update", "--yes", "--confirm", "--config", configIn(dir))
	if code != exitOK || stderr != "" {
		t.Fatalf("update without a vault process: exit code = %d, stderr = %q", code, stderr)
	}
}

// installedProgram writes a stand-in for an installed <prefix>/bin/qconnect and returns its path.
func installedProgram(t *testing.T) string {
	t.Helper()
	executable := filepath.Join(t.TempDir(), "bin", "qconnect")
	if err := os.MkdirAll(filepath.Dir(executable), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, []byte("old-program"), 0o755); err != nil {
		t.Fatal(err)
	}
	return executable
}

// newProgram is the program of a test release: a script, since an update runs the program it installs for its
// transition step.
const newProgram = "#!/bin/sh\nexit 0\n"

// chosenProgram is the program the releases of the local server carry.
var chosenProgram = newProgram

// releaseUpdater returns an updater for executable against a local release v3.1.0 whose program is
// newProgram and which is signed by a key the updater trusts. before runs right before the installed files are replaced,
// after the command's own hook.
func releaseUpdater(t *testing.T, executable string, before func()) *selfupdate.Client {
	t.Helper()
	signer := releasetest.NewSigner(t)
	return signedReleaseUpdater(t, executable, signer, signer.PublicKey(), before)
}

// signedReleaseUpdater is releaseUpdater for a release whose checksums signer signed, which the updater
// trusts only if trusted is that signer's key;
func signedReleaseUpdater(t *testing.T, executable string, signer ssh.Signer, trusted ssh.PublicKey, before func()) *selfupdate.Client {
	t.Helper()
	name, archive := selfupdatetest.Archive(t, "v3.1.0", runtime.GOOS, "amd64", []byte(chosenProgram))
	var sets []selfupdatetest.Signature
	if signer != nil {
		sets = append(sets, selfupdatetest.Current)
	}
	server := selfupdatetest.NewServer(t, selfupdatetest.Signed(t, signer, "v3.1.0", map[string][]byte{name: archive}, sets...))
	client := &selfupdate.Client{
		BaseURL: server.RepositoryAPI(), HTTPClient: server.Client(), Version: "v3.0.0", GOARCH: "amd64",
		Executable: executable,
		BeforeReplace: func(context.Context, selfupdate.Release) error {
			before()
			return nil
		},
	}
	if trusted != nil {
		client.SigningKeys = []ssh.PublicKey{trusted}
	}
	return client
}

// A call that opens a vault process between the lock and the decryption leaves none running afterwards.
func TestVaultDecryptLocksAProcessOpenedMeanwhile(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	original, decrypt := vaultProcessSupported, decryptVaultFn
	vaultProcessSupported = true
	t.Cleanup(func() { vaultProcessSupported, decryptVaultFn = original, decrypt })
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	v := vault.New(dir)
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() = %v", err)
	}
	client, err := vaultProcessClient(v)
	if err != nil {
		t.Fatalf("vaultProcessClient() = %v", err)
	}
	decryptVaultFn = func(v *vault.Vault, passphrase string) error {
		server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{})
		if err != nil {
			t.Fatalf("NewServer() = %v", err)
		}
		t.Cleanup(func() { _ = server.Close() })
		return decrypt(v, passphrase)
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))

	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "decrypt", "--confirm", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stderr, "the vault process was locked") {
		t.Fatalf("exit code = %d, stdout %q, stderr %q, want success with the lock reported", code, stdout, stderr)
	}
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Errorf("Status() = %v, want no vault process", err)
	}
}
