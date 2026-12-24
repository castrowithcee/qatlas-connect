package cli

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
	"github.com/castrowithcee/qatlas-kit/redact"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// agentTokenOfEnvironment reads no agent.env file of this machine: the search would take over one of an
// earlier version.
func agentTokenOfEnvironment() (string, string, error) {
	return vault.FindAgentToken("", "", os.Getenv)
}

// TestMain runs every test of this package as if a person ran it from an interactive terminal: almost
// every test here exercises something other than the admin check itself, and a real terminal is not
// something 'go test' can be relied on to have, in a developer's shell or in CI alike. The handful of tests
// that exercise the admin check turn this back off for their own duration with withInteractive, the same
// seam a real run leaves at kitvault.Interactive.
//
// It also keeps 'vault unlock' from starting a vault process: such a process is this test binary started
// anew, which a test enables with withVaultProcess alone. The binary started that way runs as qconnect
// itself, selected by runAsQatlasEnv, instead of running the tests; started with vaultClientEnv, it is a
// client of a vault process instead (see runVaultClient).
func TestMain(m *testing.M) {
	// Tests that create a vault in place would otherwise pay the full scrypt work factor of a real key,
	// which only the vault package's own tests need to exercise. Helper processes started from this binary
	// inherit it, since they run this TestMain too.
	vault.LowerWorkFactorForTests()
	vaultproctest.RunIfHelper()
	vaultproc.KeepEnvironmentForTests(cliTestPrefix)
	applyVaultVariables()
	lookupAgentToken = agentTokenOfEnvironment
	trustTestServers()
	if os.Getenv(runAsQatlasEnv) == "1" {
		guardTestBinary()
		registerPID()
		trustTestReleaseKey()
		if at, err := time.Parse(time.RFC3339, os.Getenv(invokeLogClockEnv)); err == nil {
			invokeLogClock = func() time.Time { return at }
		}
		prepareAsQatlas()
		code := Run(os.Args[1:], os.Stdout, os.Stderr)
		unregisterPID()
		os.Exit(code)
	}
	if mode := os.Getenv(vaultClientEnv); mode != "" {
		guardTestBinary()
		os.Exit(runVaultClient(mode))
	}
	if os.Getenv(runAsTUIEnv) == "1" {
		guardTestBinary()
		os.Exit(runAsTUI())
	}
	checkInteractive = func() bool { return true }
	// Registering every provider takes a good half second; the command tree only reads the registry.
	registryForRun = sharedRegistry
	// No test runs at a terminal; a test of the bare call sets its own.
	checkTerminal = func() bool { return false }
	vaultProcessSupported = false
	readVaultConfirm = func(string) (bool, error) { return false, vault.ErrNoTerminal }
	// Helper processes end themselves once this binary is gone (see guardTestBinary).
	_ = os.Setenv(testBinaryEnv, strconv.Itoa(os.Getpid()))
	if os.Getenv(orphanEnv) == "1" {
		os.Exit(runOrphan())
	}
	// No test finds an agent token of the machine it runs on; a test that needs one sets its own.
	lookupAgentToken = func() (string, string, error) { return "", "", nil }
	// Every start may migrate the configuration it finds and an MCP server logs to the vault directory of
	// its configuration, so no test may resolve the default one of the machine it runs on; a test that needs
	// its own sets QCONNECT_CONFIG or Options.Config.
	home, err := os.MkdirTemp("", "qatlas-cli-test-home-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("USERPROFILE", home)
	_ = os.Unsetenv("QCONNECT_CONFIG")
	_ = os.Setenv("QCONNECT_HOME", home)
	code := m.Run()
	removeSeeds()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// invokeLogClockEnv is the RFC 3339 time a test hands the vault process it starts as its log clock.
const invokeLogClockEnv = "QATLAS_CLI_TEST_LOG_CLOCK"

// cliTestPrefix starts the name of every variable the helper processes of this package read. Their vault
// processes keep these variables.
const cliTestPrefix = "QATLAS_CLI_TEST_"

const (
	// environDirEnv names a directory in which every vault process writes its environment, once fixed, to a
	// file named after its process id.
	environDirEnv = "QATLAS_CLI_TEST_ENVIRON_DIR"
	// keepEnvironmentEnv makes a vault process that is no successor keep the environment it was started
	// with, as one of an earlier release does.
	keepEnvironmentEnv = "QATLAS_CLI_TEST_KEEP_ENVIRONMENT"
	// gateEnv names a Unix socket at which a vault process stops before and after its preparation, until the
	// test that listens there lets it go on.
	gateEnv = "QATLAS_CLI_TEST_GATE"
	// invokeInVaultEnv set to 1 switches invokeInVaultProcess on in the helper processes, vault processes included.
	invokeInVaultEnv = "QATLAS_CLI_TEST_INVOKE_IN_VAULT"
	// heldToolsEnv set to 1 gives the helper processes the held tools in place of every other one.
	heldToolsEnv = "QATLAS_CLI_TEST_HELD_TOOLS"
)

// prepareAsQatlas does what the program does before Run.
func prepareAsQatlas() {
	stopAtGate("started")
	defer stopAtGate("prepared")
	if os.Getenv(keepEnvironmentEnv) != "1" || slices.Contains(os.Args, vaultproc.SuccessorFlag) {
		if err := PrepareVaultServe(os.Args[1:]); err != nil {
			panic(err)
		}
	} else {
		vaultServePrepared = true
	}
	if dir := os.Getenv(environDirEnv); dir != "" && slices.Contains(os.Args, "serve") {
		_ = os.WriteFile(filepath.Join(dir, strconv.Itoa(os.Getpid())), []byte(strings.Join(os.Environ(), "\n")), 0o600)
	}
}

// applyVaultVariables applies invokeInVaultEnv, heldToolsEnv and oldVaultVersionEnv.
func applyVaultVariables() {
	if os.Getenv(heldToolsEnv) == "1" {
		registryForRun = heldRegistry
	}
	invokeInVaultProcess = os.Getenv(invokeInVaultEnv) == "1"
	if version, err := strconv.Atoi(os.Getenv(oldVaultVersionEnv)); err == nil {
		vaultproc.SpeakVersionForTests(version)
	}
}

// stopAtGate tells the test at gateEnv, if any, the place this process reached and its process id, and waits
// for the answer.
func stopAtGate(place string) {
	path := os.Getenv(gateEnv)
	if path == "" || !slices.Contains(os.Args, "serve") {
		return
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	fmt.Fprintln(conn, place, os.Getpid())
	_, _ = conn.Read(make([]byte, 1))
}

// runAsQatlasEnv makes the test binary run as qconnect, the way a vault process it starts runs.
const runAsQatlasEnv = "QATLAS_CLI_TEST_RUN_AS_QATLAS"

// oldVaultVersionEnv makes this binary speak the vault process protocol of an earlier release. Its name
// lacks cliTestPrefix on purpose: a vault process drops it, so a successor it starts speaks the current one.
const oldVaultVersionEnv = "QATLAS_OLD_RELEASE_VAULT_VERSION"

// withInteractive overrides checkInteractive for the duration of a test.
func withInteractive(t *testing.T, ok bool) {
	t.Helper()
	original := checkInteractive
	checkInteractive = func() bool { return ok }
	t.Cleanup(func() { checkInteractive = original })
}

// Every management command refuses to run at all without an interactive terminal, before it reads the
// secret from standard input, touches the credential store, or opens a vault file: 'credential set' and
// 'credential delete' work the same for a keyring credential as for a vault one, since the check is about
// who is running the command, not about the vault it manages, if any.
func TestManagementCommandsRequireATerminal(t *testing.T) {
	dir := keyringFixture(t)
	store := secret.NewMemoryStore()
	opts := testOptionsIn(t, dir, store)
	withInteractive(t, false)

	code, stdout, stderr := runWithInput(t, opts, canaryStored+"\n",
		"credential", "set", "vault-reader", "token-id", "--config", configIn(dir))
	if code != exitUsage {
		t.Fatalf("set: exit code = %d, want %d (stderr: %s)", code, exitUsage, stderr)
	}
	if stdout != "" {
		t.Errorf("set: stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "admin-required") {
		t.Errorf("set: stderr = %q, want the admin-required code", stderr)
	}
	if strings.Contains(stderr, canaryStored) {
		t.Errorf("set: stderr = %q, want the secret kept out", stderr)
	}
	if _, err := store.Get(context.Background(), secret.StoreKey("vault-reader", "token-id")); err == nil {
		t.Error("set: the store holds an entry, want nothing written")
	}
	if len(filesIn(t, dir)) != 1 {
		t.Errorf("set: files = %v, want only the configuration", filesIn(t, dir))
	}

	code, stdout, stderr = runWithInput(t, opts, "",
		"credential", "delete", "vault-reader", "token-id", "--config", configIn(dir))
	if code != exitUsage {
		t.Fatalf("delete: exit code = %d, want %d (stderr: %s)", code, exitUsage, stderr)
	}
	if stdout != "" {
		t.Errorf("delete: stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "admin-required") {
		t.Errorf("delete: stderr = %q, want the admin-required code", stderr)
	}
}

// The vault management commands refuse the same way, whatever state the vault is in: an absent vault needs
// no passphrase, but it still needs a person at a terminal to create one.
func TestVaultManagementCommandsRequireATerminal(t *testing.T) {
	dir := vaultCredentialFixture(t)
	withInteractive(t, false)

	for _, args := range [][]string{
		{"vault", "encrypt"},
		{"vault", "passphrase"},
		{"vault", "migrate"},
		{"vault", "approve"},
		{"config", "rename", "connection", "wiki", "wiki-main"},
		{"config", "rename", "service", "wiki", "wiki-eu"},
	} {
		full := append(append([]string{}, args...), "--config", configIn(dir))
		code, stdout, stderr := runWithInput(t, &Options{}, "", full...)
		if code != exitUsage {
			t.Errorf("%v: exit code = %d, want %d (stderr: %s)", args, code, exitUsage, stderr)
		}
		if stdout != "" {
			t.Errorf("%v: stdout = %q, want empty", args, stdout)
		}
		if !strings.Contains(stderr, "admin-required") {
			t.Errorf("%v: stderr = %q, want the admin-required code", args, stderr)
		}
	}
	if len(filesIn(t, dir)) != 1 {
		t.Errorf("files = %v, want only the configuration; no command may have had any effect", filesIn(t, dir))
	}
}

// With a terminal, an encrypted and locked vault asks for its passphrase before a management command has
// any effect, whatever credential the command targets: a wrong passphrase aborts before anything is
// written, and a right one lets the command through and leaves the vault unlocked, so the write that
// follows lands directly in it rather than as a pending entry.
func TestCredentialSetAsksTheVaultPassphraseEvenForAKeyringCredential(t *testing.T) {
	dir := keyringFixture(t)
	if err := vault.New(dir).Encrypt("correct-horse-battery-staple"); err != nil {
		t.Fatalf("Encrypt() = %v", err)
	}
	store := secret.NewMemoryStore()
	red := &redact.Redactor{}
	opts := &Options{Redactor: red, Secrets: secret.NewWith(os.Getenv, store,
		secret.NewFile(filepath.Join(dir, secret.FileName)), red).WithVault(vault.New(dir), kitvault.ReadPassphrase)}

	withInteractive(t, true)
	withVaultPassphrase(t, sequencedPassphrases("wrong-passphrase"))
	code, stdout, stderr := runWithInput(t, opts, canaryStored+"\n",
		"credential", "set", "vault-reader", "token-id", "--config", configIn(dir))
	if code != exitUsage {
		t.Fatalf("wrong passphrase: exit code = %d, want %d (stderr: %s)", code, exitUsage, stderr)
	}
	if stdout != "" {
		t.Errorf("wrong passphrase: stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "does not unlock") {
		t.Errorf("wrong passphrase: stderr = %q, want the vault to refuse it", stderr)
	}
	if _, err := store.Get(context.Background(), secret.StoreKey("vault-reader", "token-id")); err == nil {
		t.Error("wrong passphrase: the keyring holds an entry, want nothing written")
	}

	withVaultPassphrase(t, sequencedPassphrases("correct-horse-battery-staple"))
	code, stdout, stderr = runWithInput(t, opts, canaryStored+"\n",
		"credential", "set", "vault-reader", "token-id", "--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("right passphrase: exit code = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("right passphrase: stdout = %q, stderr = %q, want a silent success", stdout, stderr)
	}
	got, err := store.Get(context.Background(), secret.StoreKey("vault-reader", "token-id"))
	if err != nil || got != canaryStored {
		t.Errorf("right passphrase: store holds %q (%v), want the secret", got, err)
	}
}

// A vault credential written after the admin check unlocked an encrypted vault goes straight into it: no
// pending entry is left for a later unlock to merge, because the admin check already did that work.
func TestCredentialSetVaultWritesDirectlyAfterTheAdminCheckUnlocks(t *testing.T) {
	dir := vaultCredentialFixture(t)
	v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", "already-there", "correct-horse-battery-staple")

	withInteractive(t, true)
	withVaultPassphrase(t, sequencedPassphrases("correct-horse-battery-staple"))
	code, stdout, stderr := runWithInput(t, &Options{}, canaryVault+"\n",
		"credential", "set", "wiki-vault", "token-secret", "--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("exit code = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("stdout = %q, stderr = %q, want a silent success", stdout, stderr)
	}

	if _, err := os.Stat(v.Dir() + "/pending"); err == nil {
		entries, readErr := os.ReadDir(v.Dir() + "/pending")
		if readErr == nil && len(entries) != 0 {
			t.Errorf("pending holds %d entries, want the write to have gone straight into the vault", len(entries))
		}
	}

	fresh := vault.New(dir)
	got, found, _, err := fresh.Get("wiki-vault", "token-secret", func(string) (string, error) {
		return "correct-horse-battery-staple", nil
	})
	if err != nil || !found || got != canaryVault {
		t.Fatalf("Get() = %q, %v, %v, want %q, true, nil", got, found, err, canaryVault)
	}
}

// 'vault passphrase' asks for the vault's current passphrase only once: its own prompt is the admin check's
// passphrase question, so requireAdminTerminal alone gates it, not the full requireAdmin a double-prompt run
// would otherwise produce.
func TestVaultPassphraseAsksTheCurrentOneOnlyOnce(t *testing.T) {
	dir := vaultCredentialFixture(t)
	v := vault.New(dir)
	if err := v.Encrypt("correct-horse-battery-staple"); err != nil {
		t.Fatalf("Encrypt() = %v", err)
	}
	withInteractive(t, true)
	// The current one, then the new one and its confirmation; a further prompt finds no terminal.
	withVaultPassphrase(t, sequencedPassphrases("correct-horse-battery-staple", "new-phrase", "new-phrase"))

	code, _, stderr := runWithInput(t, &Options{}, "", "vault", "passphrase", "--config", configIn(dir))
	if code != exitOK {
		t.Fatalf("passphrase: exit code = %d, want %d (stderr: %s)", code, exitOK, stderr)
	}
}

// trustTestServers lets the default transport trust the certificate every httptest TLS server presents, so
// a test can serve a https-only provider locally. The certificate is the same in every process of this test
// binary, which includes the copies it starts as qatlas.
func trustTestServers() {
	probe := httptest.NewTLSServer(http.NotFoundHandler())
	defer probe.Close()
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		base.TLSClientConfig = probe.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	}
}
