//go:build linux || darwin || windows

package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// heldProcesses has the held tools served by a vault process of its own, for callers that are processes too.
type heldProcesses struct {
	path    string
	vault   *vault.Vault
	client  *vaultproc.Client
	service *heldService
}

func newHeldProcesses(t *testing.T) *heldProcesses {
	t.Helper()
	service := newHeldService(t)
	return newProcessesFor(t, service, service.config())
}

// newProcessesFor has the tools of heldRegistry ask service, with the configuration content.
func newProcessesFor(t *testing.T, service *heldService, content string) *heldProcesses {
	t.Helper()
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	t.Setenv(heldToolsEnv, "1")
	p := &heldProcesses{service: service}
	p.path = writeConfig(t, content)
	dir := filepath.Dir(p.path)
	p.vault = seedEncryptedVault(t, dir, "kept", "token", canaryVault, "s3cret-phrase")
	approveFixture(t, p.vault, heldRegistry(), p.path)
	p.client = withVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	if code, stdout, stderr := runRegistry(t, heldRegistry(), "vault", "unlock", "--config", p.path); code != exitOK {
		t.Fatalf("unlock: exit %d, %q, %q", code, stdout, stderr)
	}
	return p
}

// call starts the command line that calls operation as a process, and returns once its request reached the service.
func (p *heldProcesses) call(t *testing.T, operation string, args ...string) (*exec.Cmd, <-chan ranCommand) {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, append(commandOf(operation, p.path), args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan ranCommand, 1)
	go func() {
		err := cmd.Wait()
		if err != nil && !errors.As(err, new(*exec.ExitError)) {
			stderr.WriteString(err.Error())
		}
		ended <- ranCommand{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	}()
	select {
	case <-p.service.reached:
	case ran := <-ended:
		t.Fatalf("%s ended before its request: %+v", operation, ran)
	}
	return cmd, ended
}

// A caller that is killed leaves the entry of its call, which the vault process writes, and ends the call.
func TestAKilledCallerLeavesTheEntryOfItsCall(t *testing.T) {
	p := newHeldProcesses(t)
	cmd, ended := p.call(t, heldChange)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	awaitCommand(t, ended)
	entry := entriesAfter(t, p.vault, 1, 0)[0]
	if entry.Operation != heldChange || entry.Connection != "held" || entry.Result != "canceled" || entry.RespBytes != nil {
		t.Errorf("entry = %+v, want the canceled call", entry)
	}
}

// When the vault process is killed during a call, its caller says what that means and writes the entry, without a
// check value. The call is not run again.
func TestACallWhoseVaultProcessIsKilledIsLoggedByItsCaller(t *testing.T) {
	for operation, text := range map[string]string{
		heldRead:   "qconnect: runtime: the vault process ended during the call; try again\n",
		heldChange: "qconnect: runtime: the vault process ended during the call; read the current state before repeating it\n",
	} {
		t.Run(operation, func(t *testing.T) {
			p := newHeldProcesses(t)
			status, err := p.client.Status(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			_, ended := p.call(t, operation)
			killProcess(status.PID)
			if ran := awaitCommand(t, ended); ran.code != exitRuntime || ran.stdout != "" || !strings.HasPrefix(ran.stderr, text) {
				t.Errorf("%+v, want the prefix %q", ran, text)
			}
			entry := entriesAfter(t, p.vault, 1, 1)[0]
			if entry.Operation != operation || entry.Result != "runtime" || entry.RespBytes != nil {
				t.Errorf("entry = %+v, want a failed call", entry)
			}
			if n := p.service.requests.Load(); n != 1 {
				t.Errorf("%d requests, want the call not repeated", n)
			}
		})
	}
}

// The vault process runs a call for a caller that was told another home directory than the process has, by which a path
// of the connection is meant. The approval, given with the directory of the process, stays.
func TestACallMeansTheHomeDirectoryOfItsCaller(t *testing.T) {
	service := newHeldService(t)
	close(service.open)
	p := newProcessesFor(t, service, strings.Replace(service.config(), "effects: [read, update]}",
		"effects: [read, update], paths: [~/work]}", 1))
	home := t.TempDir()
	project := filepath.Join(home, "work", "site")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for dir, code := range map[string]int{project: exitOK, home: exitUsage} {
		cmd := exec.Command(program, commandOf(heldRead, p.path)...)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
		out, _ := cmd.CombinedOutput()
		if got := cmd.ProcessState.ExitCode(); got != code || (code != exitOK) != strings.Contains(string(out), "unknown-connection") {
			t.Errorf("in %s: exit %d, %s, want exit %d", dir, got, out, code)
		}
	}
	if n := service.requests.Load(); n != 1 {
		t.Errorf("%d requests reached the service, want 1", n)
	}
}

// 'vault lock' ends the vault process during a call, which leaves the entry before.
func TestLockEndsTheVaultProcessDuringACall(t *testing.T) {
	p := newHeldProcesses(t)
	_, ended := p.call(t, heldRead)
	if code, stdout, stderr := runRegistry(t, heldRegistry(), "vault", "lock", "--config", p.path); code != exitOK {
		t.Fatalf("lock: exit %d, %q, %q", code, stdout, stderr)
	}
	if ran := awaitCommand(t, ended); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, "qconnect: vault-locked: ") {
		t.Errorf("%+v, want vault-locked", ran)
	}
	if entry := entriesAfter(t, p.vault, 1, 0)[0]; entry.Result != "vault-locked" {
		t.Errorf("entry = %+v, want the result vault-locked", entry)
	}
}
