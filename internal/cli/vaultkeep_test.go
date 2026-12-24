//go:build linux || darwin || windows

package cli

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// keptVaultFixture is a configuration whose connection reads an encrypted, approved vault credential from a
// local BookStack, with the vault kept unlocked through 'vault settings --keep-unlocked' and no vault process
// running. Its home, where the machine key is kept, is the test's own. It returns the configuration directory,
// the client of its vault process, and the machine key file.
func keptVaultFixture(t *testing.T) (string, *vaultproc.Client, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := vaultCredentialFixture(t)
	server := pagesServer(t)
	// A secret of the encrypted vault reaches the test server only with its certificate approved.
	certs := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	trustConfig(t, dir, trustService{name: "wiki", url: server.URL, certs: certs})
	v := seedEncryptedVault(t, dir, "wiki-vault", "token-id", canaryVault, "s3cret-phrase")
	if err := v.Set("wiki-vault", "token-secret", "second-"+canaryVault, nil); err != nil {
		t.Fatal(err)
	}
	approveConnections(t, dir, v)
	client := withVaultProcess(t, dir)

	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	var asked string
	withVaultConfirm(t, func(question string) (bool, error) { asked = question; return true, nil })
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "settings", "--keep-unlocked", "--config", configIn(dir))
	if code != exitOK || asked == "" || !strings.Contains(stderr, "every program of this user can open the vault") ||
		!strings.Contains(stderr, "copies the whole disk") {
		t.Fatalf("settings --keep-unlocked: exit %d, asked %q, stdout %q, stderr %q, want the warning and a question",
			code, asked, stdout, stderr)
	}
	withVaultPassphrase(t, func(string) (string, error) {
		t.Error("the passphrase was asked for")
		return "", vault.ErrNoTerminal
	})
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() = %v, want no vault process yet", err)
	}
	path, err := vault.MachineKeyPath(vault.New(dir).Dir())
	if err != nil {
		t.Fatal(err)
	}
	return dir, client, path
}

// invokeAsProcess runs 'qconnect invoke bookstack.pages.get' in a process of its own, as an agent's call does.
func invokeAsProcess(t *testing.T, dir string) (int, string, string) {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, "invoke", "bookstack.pages.get", "--config", configIn(dir))
	cmd.Stdin = strings.NewReader(`{"id":1}`)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// aliveRegistered counts the processes of the registry that still run, once those ending have ended.
func aliveRegistered(t *testing.T, want int) int {
	t.Helper()
	alive := 0
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		entries, _ := os.ReadDir(os.Getenv(pidRegistryEnv))
		alive = 0
		for _, e := range entries {
			if pid, err := strconv.Atoi(e.Name()); err == nil && processAlive(pid) {
				alive++
			}
		}
		if alive == want || time.Now().After(deadline) {
			return alive
		}
	}
}

// With the vault kept unlocked and no vault process, two calls at once both read the vault without a
// passphrase and leave one vault process; once that one is gone, a call over MCP opens the vault again.
func TestKeptUnlockedVaultOpensForCLIAndMCP(t *testing.T) {
	dir, client, path := keptVaultFixture(t)
	key, _ := os.ReadFile(path)

	var wg sync.WaitGroup
	results := make([][3]string, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, stdout, stderr := invokeAsProcess(t, dir)
			results[i] = [3]string{strconv.Itoa(code), stdout, stderr}
		}()
	}
	wg.Wait()
	for i, r := range results {
		if r[0] != "0" || !strings.Contains(r[1], "Alpha|Beta") {
			t.Fatalf("call %d: exit %s, stdout %q, stderr %q", i, r[0], r[1], r[2])
		}
		noMachineKeyIn(t, path, key, r[1], r[2])
	}
	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("Status() = %v", err)
	}
	if alive := aliveRegistered(t, 1); alive != 1 {
		t.Fatalf("%d processes run after two calls at once, want the one vault process %d", alive, status.PID)
	}

	// A vault process that is gone without a lock of the vault, as after a restart, is started again.
	if err := client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), client)
	opts := &Options{Config: configIn(dir)}
	opts.unattended = true
	input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{` + mcpTestMeta +
		`,"name":"invoke","arguments":{"operation":"bookstack.pages.get","arguments":{"id":1}}}}` + "\n"
	responses, stderr := runMCPWithOptions(t, sharedRegistry(), input, opts)
	if result := toolResultFrom(t, responses["1"]); result.IsError || !strings.Contains(result.Content[0].Text, "Alpha|Beta") {
		t.Fatalf("MCP invoke = %+v, stderr %q, want the page", result, stderr)
	}
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status() after the MCP call = %v, want a vault process", err)
	}
	noMachineKeyIn(t, path, key, stderr)
	noMachineKeyBelow(t, dir, path, key)
}

// At a terminal too, a call opens a kept vault with its machine key, without a question.
func TestKeptUnlockedVaultOpensForACallAtATerminal(t *testing.T) {
	dir, _, _ := keptVaultFixture(t)
	code, stdout, stderr := runWithInput(t, &Options{}, `{"id":1}`, "invoke", "bookstack.pages.get", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "Alpha|Beta") {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// 'vault lock' takes the machine key away: every later call, each in a process of its own, finds the vault
// locked until the passphrase is given, which makes a new machine key.
func TestVaultLockKeepsAKeptVaultLocked(t *testing.T) {
	dir, client, path := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "lock", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "the vault is locked") || stderr != "" {
		t.Fatalf("lock: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file after a lock: %v, want it gone", err)
	}
	noMachineKeyAfterAManagingAction(t, dir, path)
	for i := 0; i < 2; i++ {
		if code, _, stderr := invokeAsProcess(t, dir); code == 0 || !strings.Contains(stderr, "vault-locked") {
			t.Fatalf("invoke %d after the lock: exit %d, stderr %q, want vault-locked", i, code, stderr)
		}
		if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
			t.Fatalf("Status() after the lock = %v, want no vault process", err)
		}
	}

	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "unlock", "--config", configIn(dir)); code != exitOK {
		t.Fatalf("unlock: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the machine key file after the unlock: %v", err)
	}
	if err := client.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	awaitLocked(context.Background(), client)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke after the unlock and a restart: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// A vault opened with its machine key proves no person: managing, agent tokens, the settings and approving
// still ask for the passphrase, and a wrong one, or none, changes nothing.
func TestAVaultOpenedWithItsMachineKeyStillNeedsThePassphrase(t *testing.T) {
	dir, client, _ := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status() = %v, want the vault open in a vault process", err)
	}
	commands := [][]string{
		{"vault", "settings"},
		{"vault", "settings", "--keep-unlocked=false"},
		{"vault", "token", "list"},
		{"vault", "approve"},
		{"credential", "set", "wiki-vault", "token-id"},
	}
	for _, args := range commands {
		asked := 0
		withVaultPassphrase(t, func(string) (string, error) { asked++; return "wrong-phrase", nil })
		args = append(args, "--config", configIn(dir))
		code, stdout, stderr := runWithInput(t, &Options{}, "changed-value\n", args...)
		if code == exitOK || asked == 0 {
			t.Errorf("%v: exit %d, passphrase asked %d times, stdout %q, stderr %q, want the passphrase refused",
				args, code, asked, stdout, stderr)
		}
	}
	withInteractive(t, false)
	code, _, stderr := runWithInput(t, &Options{}, "", "vault", "settings", "--config", configIn(dir))
	if code == exitOK || !strings.Contains(stderr, "admin-required") {
		t.Fatalf("settings without a terminal: exit %d, stderr %q, want admin-required", code, stderr)
	}
	if v := vault.New(dir); !keepsUnlocked(t, v) {
		t.Fatal("a refused command changed the setting")
	}
}

// keepsUnlocked reads the setting with the passphrase.
func keepsUnlocked(t *testing.T, v *vault.Vault) bool {
	t.Helper()
	if _, err := v.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	defer v.Forget()
	settings, err := v.Settings()
	if err != nil {
		t.Fatal(err)
	}
	return settings.KeepUnlocked
}

// A rollback locks the vault as 'vault lock' does: the machine key is gone and the next call finds the vault
// locked.
func TestRollbackTakesTheMachineKeyAway(t *testing.T) {
	dir, client, path := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	r := &vaultReplacement{opts: &Options{Config: configIn(dir)}, lock: true}
	r.before(context.Background(), selfupdate.Release{Rollback: true})
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() after the rollback = %v, want no vault process", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file after a rollback: %v, want it gone", err)
	}
	if code, _, stderr := invokeAsProcess(t, dir); code == 0 || !strings.Contains(stderr, "vault-locked") {
		t.Fatalf("invoke after the rollback: exit %d, stderr %q, want vault-locked", code, stderr)
	}
}

// noMachineKeyIn fails if any text carries the machine key or its path.
func noMachineKeyIn(t *testing.T, path string, key []byte, texts ...string) {
	t.Helper()
	secret := strings.TrimSpace(string(key))
	for _, text := range texts {
		if secret != "" && strings.Contains(text, secret) || strings.Contains(text, path) ||
			strings.Contains(text, filepath.Base(path)) {
			t.Errorf("output carries the machine key or its path: %q", text)
		}
	}
}

// noMachineKeyBelow fails if a file below the configuration directory, the invocation log and every backup
// among them, carries the machine key or its path, or a backup carries the vault's key file for it.
func noMachineKeyBelow(t *testing.T, dir, path string, key []byte) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.Contains(p, "backups") && strings.Contains(d.Name(), vault.MachineKeyFile) {
			t.Errorf("%s is a backup of the vault's key file for the machine key", p)
		}
		data, _ := os.ReadFile(p)
		noMachineKeyIn(t, path, key, string(data))
		return nil
	})
}

// Turning keeping unlocked off locks the vault again: its vault process, started without limits, is locked,
// and the machine key is gone.
func TestTurningKeepUnlockedOffLocksTheVault(t *testing.T) {
	dir, client, path := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "settings", "--keep-unlocked=false",
		"--config", configIn(dir))
	if code != exitOK || !strings.Contains(stderr, "locked because the vault is no longer kept unlocked") {
		t.Fatalf("settings --keep-unlocked=false: exit %d, stdout %q, stderr %q, want the lock named", code, stdout, stderr)
	}
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() after turning it off = %v, want no vault process", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file after turning it off: %v, want it gone", err)
	}
}

// After the vault process locked itself on an update, the machine key goes, and a vault process a call opened
// with it in between is locked again.
func TestAnUpdateLockLocksAProcessOpenedInBetween(t *testing.T) {
	dir, client, path := keptVaultFixture(t)
	if code, stdout, stderr := invokeAsProcess(t, dir); code != 0 {
		t.Fatalf("invoke: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if note := removeMachineKeyAfterLock(context.Background(), vault.New(dir), client); note != "" {
		t.Fatalf("removeMachineKeyAfterLock() = %q", note)
	}
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() = %v, want the vault process opened in between locked", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file: %v, want it gone", err)
	}
}

// noMachineKeyAfterAManagingAction fails if proving the passphrase for a managing action brings the machine
// key back after a lock.
func noMachineKeyAfterAManagingAction(t *testing.T, dir, path string) {
	t.Helper()
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "settings", "--config", configIn(dir)); code != exitOK {
		t.Fatalf("settings: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file after a managing action: %v, want it still gone", err)
	}
}
