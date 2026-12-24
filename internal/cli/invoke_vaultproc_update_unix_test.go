//go:build linux || darwin

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// callUpdateRig is an installed program with its vault process and the service its tools call. All of them but the
// service are processes, as an update meets them.
type callUpdateRig struct {
	service *updateService
	path    string
	vault   *vault.Vault
	program string
	content []byte
	env     []string
	// earlier are the variables that make the program before the update one of an earlier release.
	earlier []string
	old     int
	// last is the command run last.
	last *exec.Cmd
	// oldEnded is closed once the process of the program before the update ended.
	oldEnded <-chan struct{}
}

func newCallUpdateRig(t *testing.T, prepare func(v *vault.Vault, snap *vault.Snapshot), earlier ...string) *callUpdateRig {
	t.Helper()
	service := newUpdateService(t)
	r := newCallUpdateRigOf(t, service.config(), prepare, earlier...)
	r.service = service
	return r
}

// newCallUpdateRigOf is newCallUpdateRig with the configuration content and no service.
func newCallUpdateRigOf(t *testing.T, content string, prepare func(v *vault.Vault, snap *vault.Snapshot), earlier ...string) *callUpdateRig {
	t.Helper()
	r := &callUpdateRig{earlier: earlier}
	runtimeDir := shortRuntimeDir(t)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	r.path = writeConfig(t, content)
	r.vault = seedEncryptedVault(t, filepath.Dir(r.path), "kept", "token", canaryVault, "s3cret-phrase")
	for role, value := range map[string]string{config.RoleClientID: "synthetic-client",
		config.RoleRefreshToken: "synthetic-refresh-0"} {
		if err := r.vault.Set("consent", role, value, nil); err != nil {
			t.Fatal(err)
		}
	}
	approveFixture(t, r.vault, heldRegistry(), r.path)
	snap, err := r.vault.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(r.vault, &snap)
	}

	r.program, r.content = copiedProgram(t)
	signer := releasetest.NewSigner(t)
	files, _ := json.Marshal(testRelease(t, r.content, signer))
	r.env = append([]string{"XDG_RUNTIME_DIR=" + runtimeDir, "HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"),
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(runtimeDir, "none"),
		runAsQatlasEnv + "=1", heldToolsEnv + "=1", pidRegistry(t),
		testReleaseKeyEnv + "=" + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))),
		vaultClientEnv + "_DIR=" + filepath.Dir(r.path), vaultClientEnv + "_RELEASE=" + string(files)}, guardEnv()...)
	old, ended := startVaultServe(t, r.program, r.path, snap, slices.Concat(r.env, r.earlier))
	r.old, r.oldEnded = old.Process.Pid, ended
	return r
}

// update installs the program anew, as an update does, and returns the process that serves the vault then.
func (r *callUpdateRig) update(t *testing.T) int {
	t.Helper()
	return r.updateFrom(t, r.old)
}

// updateFrom is update where the process previous serves the vault.
func (r *callUpdateRig) updateFrom(t *testing.T, previous int) int {
	t.Helper()
	env := slices.DeleteFunc(slices.Concat(r.env, r.earlier), func(entry string) bool {
		return strings.HasPrefix(entry, runAsQatlasEnv+"=")
	})
	return updateProgram(t, r.program, r.content, env, previous)
}

// run runs the installed program beside the test.
func (r *callUpdateRig) run(t *testing.T, args ...string) <-chan ranCommand {
	t.Helper()
	cmd := exec.Command(r.program, append(args, "--config", r.path)...)
	cmd.Env = r.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	r.last = cmd
	ended := make(chan ranCommand, 1)
	go func() {
		_ = cmd.Wait()
		ended <- ranCommand{cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()}
	}()
	return ended
}

func (r *callUpdateRig) call(t *testing.T, operation string) <-chan ranCommand {
	t.Helper()
	return r.run(t, strings.Split(map[string]string{
		heldRead:     "invoke " + heldRead + " --connection held",
		heldChange:   "invoke " + heldChange + " --connection held --confirm",
		heldWait:     "wait " + heldWait + " --connection held",
		rotatingRead: "invoke " + rotatingRead + " --connection rotating",
		rotatingWait: "wait " + rotatingWait + " --connection rotating",
	}[operation], " ")...)
}

func (r *callUpdateRig) oldRuns() bool {
	select {
	case <-r.oldEnded:
		return false
	default:
		return true
	}
}

func (r *callUpdateRig) awaitOldEnd(t *testing.T) {
	t.Helper()
	select {
	case <-r.oldEnded:
	case <-time.After(30 * time.Second):
		t.Fatal("the process of the program before the update still runs after its last call")
	}
}

// results returns how often the log holds each operation with its result, once it holds want entries, each with a
// check value and in one chain.
func (r *callUpdateRig) results(t *testing.T, want int) map[string]int {
	t.Helper()
	results := map[string]int{}
	for _, entry := range entriesAfter(t, r.vault, want, 0) {
		results[entry.Operation+" "+entry.Result]++
	}
	return results
}

func wantPass(t *testing.T, ran ranCommand) {
	t.Helper()
	if ran.code != exitOK || !strings.Contains(ran.stdout, `{"result":"pass"}`) || strings.Contains(ran.stderr, "warning") {
		t.Errorf("%+v, want the result of the call", ran)
	}
}

func wantCounts(t *testing.T, got map[string]int, want map[string]int) {
	t.Helper()
	for name, n := range want {
		if got[name] != n {
			t.Errorf("the log holds %q %d times, want %d; it holds %v", name, got[name], n, got)
		}
	}
}

// Calls that run during an update keep their answers, and the program after it serves others meanwhile.
func TestUpdateKeepsRunningCalls(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	release := r.service.hold("/held")
	reads, changes := r.call(t, heldRead), r.call(t, heldChange)
	r.service.await(t, "/held", reads)
	r.service.await(t, "/held", changes)

	successor := r.update(t)
	r.service.pass("/held")
	for range 3 {
		wantPass(t, awaitCommand(t, r.call(t, heldRead)))
	}
	if !r.oldRuns() {
		t.Error("the old process ended before its calls")
	}
	release()
	wantPass(t, awaitCommand(t, reads))
	wantPass(t, awaitCommand(t, changes))
	r.awaitOldEnd(t)
	if !processAlive(successor) {
		t.Error("the successor ended with the old process")
	}
	wantCounts(t, r.results(t, 6), map[string]int{"vault.handover success": 1, heldRead + " success": 4,
		heldChange + " success": 1})
}

// After the update from an earlier release, whose vault process runs no calls, they run without the user doing anything.
// Until then a call of the new program says what is in its way.
func TestCallsRunAfterTheUpdateFromAnEarlierRelease(t *testing.T) {
	r := newCallUpdateRig(t, nil, oldVaultVersionEnv+"="+strconv.Itoa(vaultproc.Version-1))
	if ran := awaitCommand(t, r.call(t, heldRead)); ran.code != exitRuntime || !strings.Contains(ran.stderr, "another protocol version") {
		t.Errorf("%+v, want the earlier process named", ran)
	}
	r.update(t)
	r.awaitOldEnd(t)
	r.service.pass("/held")
	wantPass(t, awaitCommand(t, r.call(t, heldRead)))
}

// A wait ends with an update and says to start it again.
func TestUpdateEndsAWait(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	r.service.hold("/held")
	wait := r.call(t, heldWait)
	r.service.await(t, "/held", wait)
	r.update(t)
	ran := awaitCommand(t, wait)
	if ran.code != exitRuntime || ran.stdout != "" || !strings.HasPrefix(ran.stderr,
		"qconnect: updated: an update of qconnect ended the wait before its result; start the wait again\n") {
		t.Errorf("%+v, want the wait ended by the update", ran)
	}
	r.awaitOldEnd(t)
	wantCounts(t, r.results(t, 2), map[string]int{"vault.handover success": 1, heldWait + " updated": 1})
	r.service.pass("/held")
	wantPass(t, awaitCommand(t, r.call(t, heldWait)))
}

// wantOneRedemption checks that the service got every refresh token once and that the vault holds the last one.
func (r *callUpdateRig) wantOneRedemption(t *testing.T, renewals int) {
	t.Helper()
	redeemed, current := r.service.tokens()
	seen := map[string]bool{}
	for _, token := range redeemed {
		if seen[token] {
			t.Errorf("the refresh token %s was redeemed twice: %v", token, redeemed)
		}
		seen[token] = true
	}
	v := vault.New(filepath.Dir(r.path))
	stored, _, _, err := v.Get("consent", config.RoleRefreshToken, offeringPassphrase("s3cret-phrase"))
	if err != nil || stored != current || len(redeemed) != renewals {
		t.Errorf("the vault holds %q, %v after %d renewals, want %q after %d", stored, err, len(redeemed), current, renewals)
	}
}

// A refresh token that rotates in the old process after the handover reaches the vault, and the new process renews
// the credential only after that, with the new token.
func TestUpdateKeepsARotatedRefreshToken(t *testing.T) {
	for _, operation := range []string{rotatingRead, rotatingWait} {
		t.Run(operation, func(t *testing.T) {
			r := newCallUpdateRig(t, nil)
			release := r.service.hold("/token")
			before := r.call(t, operation)
			r.service.await(t, "/token", before)
			r.update(t)
			r.service.pass("/token")
			if operation == rotatingWait {
				if ran := awaitCommand(t, before); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, "qconnect: updated: ") {
					t.Errorf("%+v, want the wait ended while its renewal runs", ran)
				}
			}
			after := r.call(t, rotatingRead)
			select {
			case path := <-r.service.arrived:
				t.Errorf("a request for %s while the old process renews the credential", path)
			case ran := <-after:
				t.Fatalf("%+v while the old process renews the credential", ran)
			case <-time.After(2 * time.Second):
			}
			release()
			wantPass(t, awaitCommand(t, after))
			if operation == rotatingRead {
				wantPass(t, awaitCommand(t, before))
			}
			r.awaitOldEnd(t)
			r.wantOneRedemption(t, 2)
			wantCounts(t, r.results(t, 5), map[string]int{"credential.store-refresh-token success": 2, "vault.handover success": 1})
		})
	}
}

// A call of the old process that has its access token does not hold up the renewals of the new one.
func TestUpdateRenewsBesideACallThatHasItsToken(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	release := r.service.hold("/items")
	before := r.call(t, rotatingRead)
	r.service.await(t, "/token", before)
	r.service.await(t, "/items", before)
	r.update(t)
	r.service.pass("/items")
	wantPass(t, awaitCommand(t, r.call(t, rotatingRead)))
	if !r.oldRuns() {
		t.Error("the old process ended before its call")
	}
	release()
	wantPass(t, awaitCommand(t, before))
	r.awaitOldEnd(t)
	r.wantOneRedemption(t, 2)
}

// Interrupting a call the old process still runs ends it, although the successor serves the channel.
func TestInterruptEndsACallAfterAnUpdate(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	r.service.hold("/held")
	call := r.call(t, heldChange)
	command := r.last
	r.service.await(t, "/held", call)
	r.update(t)
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if ran := awaitCommand(t, call); ran.code != exitInterrupted {
		t.Errorf("%+v, want exit %d", ran, exitInterrupted)
	}
	r.awaitOldEnd(t)
	wantCounts(t, r.results(t, 2), map[string]int{heldChange + " canceled": 1})
}

// A second update ends the calls of the process before the first one, and says so.
func TestASecondUpdateEndsTheCallsOfTheOldestProcess(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	r.service.hold("/held")
	reads, changes := r.call(t, heldRead), r.call(t, heldChange)
	r.service.await(t, "/held", reads)
	r.service.await(t, "/held", changes)
	r.updateFrom(t, r.update(t))
	r.awaitOldEnd(t)
	if ran := awaitCommand(t, reads); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr,
		"qconnect: updated: an update of qconnect ended the call; try again\n") {
		t.Errorf("%+v, want the call ended by the update", ran)
	}
	if ran := awaitCommand(t, changes); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr,
		"qconnect: updated: an update of qconnect ended the call; read the current state before repeating it\n") {
		t.Errorf("%+v, want the change ended by the update", ran)
	}
	wantCounts(t, r.results(t, 4), map[string]int{"vault.handover success": 2, heldRead + " updated": 1,
		heldChange + " updated": 1})
}

// A lock ends both processes and reports only then.
func TestLockAfterAnUpdateEndsBothProcesses(t *testing.T) {
	r := newCallUpdateRig(t, nil)
	r.service.hold("/held")
	call := r.call(t, heldRead)
	r.service.await(t, "/held", call)
	successor := r.update(t)
	if ran := awaitCommand(t, r.run(t, "vault", "lock")); ran.code != exitOK {
		t.Fatalf("lock: %+v", ran)
	}
	// A process that ended still has its id until its parent, for the successor the system, took note of it.
	for deadline := time.Now().Add(2 * time.Second); r.oldRuns() || processAlive(successor); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("a vault process runs after the lock succeeded")
		}
	}
	if ran := awaitCommand(t, call); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, "qconnect: vault-locked: ") {
		t.Errorf("%+v, want vault-locked", ran)
	}
	wantCounts(t, r.results(t, 2), map[string]int{heldRead + " vault-locked": 1})
}

// The maximum unlock time counts from the unlock on through an update and ends both processes.
func TestMaximumUnlockTimeEndsBothProcessesAfterAnUpdate(t *testing.T) {
	const left = 15 * time.Second
	r := newCallUpdateRig(t, func(v *vault.Vault, snap *vault.Snapshot) {
		settings := vault.DefaultSettings()
		settings.MaxUnlock = settings.IdleTimeout
		if err := v.SetSettings(settings); err != nil {
			t.Fatal(err)
		}
		unlocked := time.Now().Add(left - settings.MaxUnlock)
		snap.UnlockedAt = &unlocked
	})
	r.service.hold("/held")
	call := r.call(t, heldRead)
	r.service.await(t, "/held", call)
	successor := r.update(t)
	if ran := awaitCommand(t, call); ran.code != exitRuntime || !strings.HasPrefix(ran.stderr, "qconnect: vault-locked: ") {
		t.Errorf("%+v, want vault-locked", ran)
	}
	r.awaitOldEnd(t)
	for deadline := time.Now().Add(20 * time.Second); processAlive(successor); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the successor still runs after the maximum unlock time")
		}
	}
}
