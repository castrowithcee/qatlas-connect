//go:build linux || darwin

package vaultproc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// runLateHelper is a program that an update replaces while three calls are accepted that did not send their request
// yet: an invoke, a wait and a connection test. It starts the vault process, plays the update and prints how both calls end. Started as
// a vault process it runs the calls.
func runLateHelper(spec helperSpec) int {
	if slices.Contains(os.Args, "serve") {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(spec.TrustedKey))
		if err != nil {
			return 2
		}
		if Serve(context.Background(), ServeOptions{ConfigPath: spec.ConfigPath, Version: "v9.9.9",
			Successor: slices.Contains(os.Args, SuccessorFlag), TrustedKeys: []ssh.PublicKey{key}, Execute: readTheSecret}) != nil {
			return 1
		}
		return 0
	}
	if err := updateBeforeTheRequests(spec); err != nil {
		fmt.Println("error", err)
		return 1
	}
	return 0
}

// readTheSecret is an Execute that answers the secret of the scope a request names.
func readTheSecret(ctx context.Context, call *Call) Executed {
	answer := func(text string) Executed { return Executed{Outcome: []byte(text), Entry: callEntry} }
	var scope vault.Scope
	if err := json.Unmarshal(call.Request, &scope); err != nil {
		return answer("the request cannot be read")
	}
	call.Secrets.Bind(scope)
	if err := call.Secrets.Take("renewal"); err != nil {
		return answer(err.Error())
	}
	value, _, err := call.Secrets.Get(ctx, scope.Credential, "token", scope)
	if err != nil {
		return answer(err.Error())
	}
	return answer("secret " + value)
}

// startForLate starts the vault process of the program that runs.
func startForLate(ctx context.Context, spec helperSpec) (*Client, error) {
	v := vault.New(filepath.Dir(spec.ConfigPath))
	if _, err := v.Unlock(testPassphrase); err != nil {
		return nil, err
	}
	snap, err := v.Snapshot()
	if err != nil {
		return nil, err
	}
	client, err := ProcessClientOf(v)
	if err != nil {
		return nil, err
	}
	status, err := StartProcess(ctx, spec.ConfigPath, snap, client)
	fmt.Println("process", status.PID)
	return client, err
}

// updateLate replaces the program that runs and has its vault process hand the vault over.
func updateLate(ctx context.Context, client *Client, spec helperSpec) error {
	var files ReleaseFiles
	if err := json.Unmarshal([]byte(spec.Release), &files); err != nil {
		return err
	}
	_, handover, err := client.PrepareHandover(ctx, files)
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.Rename(program+".new", program); err != nil {
		return err
	}
	successor, err := handover.Commit(ctx)
	fmt.Println("process", successor)
	return err
}

func updateBeforeTheRequests(spec helperSpec) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	client, err := startForLate(ctx, spec)
	if err != nil {
		return err
	}
	accept := func(op string) (*Answer, error) {
		a := &Answer{client: client}
		a.conn, a.hangUp = context.WithCancel(ctx)
		var err error
		if a.call, err = client.kit().CallLong(ctx, op, announce(len(spec.Line))); err != nil {
			return nil, err
		}
		a.lines = bufio.NewReader(a.call)
		_, err = a.lines.ReadString('\n')
		return a, err
	}
	invoke, err := accept(opInvoke)
	if err != nil {
		return err
	}
	wait, err := accept(opWait)
	if err != nil {
		return err
	}
	test, err := accept(opTest)
	if err != nil {
		return err
	}

	if err := updateLate(ctx, client, spec); err != nil {
		return err
	}

	if err := invoke.sendRequest([]byte(spec.Line)); err != nil {
		return err
	}
	outcome, err := invoke.lines.ReadString('\n')
	fmt.Println("invoke", strings.TrimSpace(outcome), err)
	if _, err = test.call.Write([]byte(spec.Line)); err == nil {
		outcome, err = test.lines.ReadString('\n')
	}
	fmt.Println("test", strings.TrimSpace(outcome), err)
	err = wait.sendRequest([]byte(spec.Line))
	if err == nil {
		_, err = wait.lines.ReadString('\n')
	}
	cause := notRunCause(err)
	fmt.Println("wait", notRun(err), errors.Is(cause, ErrUpdatedBeforeCall))
	_, err = client.invokeAtSuccessor(ctx, Invocation{Request: []byte(spec.Line), Waits: true})
	fmt.Println("again", errors.Is(err, ErrUpdatedBeforeCall))
	return nil
}

// A call accepted before a handover whose secret is read only after it gets that secret in the old process, as a connection test does. A wait
// accepted then does not run, which its client learns, and the successor refuses a client of the replaced program.
func TestCallsAcceptedBeforeAHandover(t *testing.T) {
	tv := newTestVault(t)
	content, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), programName)
	for _, path := range []string{program, program + ".new"} {
		done(t, os.WriteFile(path, content, 0o700))
	}
	signer := releasetest.NewSigner(t)
	files, _ := json.Marshal(writeRelease(t, content, signer))
	scope, _ := json.Marshal(tv.scope)
	spec, _ := json.Marshal(helperSpec{Mode: "late", ConfigPath: filepath.Join(tv.dir, "config.yaml"), Line: string(scope),
		Release: string(files), TrustedKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))})
	cmd := exec.CommandContext(withTimeout(t), program)
	cmd.Env = append(os.Environ(), helperEnv+"="+string(spec))
	out, _ := cmd.CombinedOutput()

	var said []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if text, ok := strings.CutPrefix(line, "process "); ok {
			if pid, err := strconv.Atoi(text); err == nil && pid > 1 {
				t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			}
			continue
		}
		said = append(said, line)
	}
	if want := []string{"invoke secret " + testSecret + " <nil>", "test secret " + testSecret + " <nil>", "wait true true", "again true"}; !slices.Equal(said, want) {
		t.Fatalf("the program said %q, want %q", said, want)
	}
}
