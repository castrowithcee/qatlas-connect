//go:build linux || darwin

package secret

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const processPassphrase = "synthetic-passphrase-41c7"

// processFixture builds an encrypted vault holding canaryVault and a resolver over it that asks the vault
// process, with the socket in a runtime directory of the test's own. The resolver's vault stays locked; ask
// fails the test when it is consulted at all.
func processFixture(t *testing.T) (*Resolver, string) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	dir := t.TempDir()
	offer := func(string) (string, error) { return processPassphrase, nil }
	v := vault.New(dir)
	if err := v.Set(credName, role, canaryVault, offer); err != nil {
		t.Fatalf("vault Set() = %v", err)
	}
	approveWiki(t, v)
	ask := func(string) (string, error) {
		t.Errorf("the passphrase was asked for")
		return "", vault.ErrNoTerminal
	}
	r := NewWith(func(string) string { return "" }, nil, nil, &redact.Redactor{}).WithVault(vault.New(dir), ask)
	r.process = true
	return r, dir
}

// shortRuntimeDir is a new runtime directory of the test's own for the vault socket. t.TempDir() nests the
// full test name, which overflows a socket path below a long temporary directory such as the per-user one of
// macOS or a long GOTMPDIR. The directory made here and the socket name below it take 48 of the 103 bytes a
// socket path may have, so a temporary directory longer than the rest gives way to /tmp.
func shortRuntimeDir(t *testing.T) string {
	t.Helper()
	base := ""
	if len(os.TempDir()) > 55 {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "qv")
	if err != nil {
		t.Fatalf("MkdirTemp() = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// startProcess serves the vault in dir from this test process, the way 'qconnect vault unlock' hands it to a
// vault process. key replaces the vault's own key when it is not nil.
func startProcess(t *testing.T, dir string, key *kitvault.Key) *vaultproc.Server {
	t.Helper()
	v := vault.New(dir)
	if _, err := v.Unlock(processPassphrase); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() = %v", err)
	}
	if key != nil {
		snap.Identity = key.Text()
	}
	s, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{Execute: runCallBody(dir)})
	if err != nil {
		t.Fatalf("NewServer() = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// callBodies holds by request what the calls of inVaultProcess do.
var callBodies sync.Map

// runCallBody is the Execute of the vault processes of these tests, for the vault below dir.
func runCallBody(dir string) vaultproc.Execute {
	return func(ctx context.Context, call *vaultproc.Call) vaultproc.Executed {
		if body, ok := callBodies.Load(string(call.Request)); ok {
			body.(func(context.Context, *Resolver))(ctx, ForCall(dir, call.Secrets, &redact.Redactor{}))
		}
		return vaultproc.Executed{Outcome: []byte("done"), Entry: invokelog.Fields{Path: "cli", Operation: "wiki.pages.get",
			Effect: "read", Result: "success"}}
	}
}

// inVaultProcess runs body as a tool call in the vault process of the vault below dir, with the resolver it has there.
func inVaultProcess(t *testing.T, dir string, body func(ctx context.Context, r *Resolver)) {
	t.Helper()
	client, err := vaultproc.ProcessClientOf(vault.New(dir))
	if err != nil {
		t.Fatal(err)
	}
	id := rand.Text()
	callBodies.Store(id, body)
	defer callBodies.Delete(id)
	answer, err := client.Invoke(t.Context(), vaultproc.Invocation{Request: []byte(id)})
	if err != nil {
		t.Fatalf("Invoke() = %v", err)
	}
	_ = answer.Logged(nil)
}

// resolvedInProcess is what a call through resolved finds for role of credName in the vault process.
func resolvedInProcess(t *testing.T, dir string, resolved *config.Resolved, role string) (value Value, sealed bool, err error) {
	t.Helper()
	inVaultProcess(t, dir, func(ctx context.Context, r *Resolver) {
		ctx = r.ForConnection(ctx, resolved)
		value, err = r.Resolve(ctx, credName, vaultCred(), role)
		sealed = Sealed(ctx)
	})
	return value, sealed, err
}

// wantTold fails unless r learns that the vault holds role, and unless one it does not hold is missing, in the vault
// process and for r outside it.
func wantTold(t *testing.T, r *Resolver, dir string) {
	t.Helper()
	if source, _ := r.StatusContext(throughWiki(), credName, vaultCred(), role); source != SourceVault {
		t.Errorf("StatusContext() = %s, want the vault", source)
	}
	_, outside := r.Resolve(throughWiki(), credName, vaultCred(), "other")
	_, _, inside := resolvedInProcess(t, dir, wikiConnection(), "other")
	for where, err := range map[string]error{"outside": outside, "inside": inside} {
		if !errors.As(err, new(*MissingSecretError)) {
			t.Errorf("Resolve() %s the process of a role it does not hold = %v, want *MissingSecretError", where, err)
		}
	}
}

// The vault process uses what a locked vault holds in the calls it runs. A resolver outside, one built before the process
// started and one that never asks for a passphrase alike, learns that the secret is there and never gets it; once the
// process locks, the vault is locked again.
func TestResolveWithTheVaultProcess(t *testing.T) {
	for _, unattended := range []bool{true, false} {
		r, dir := processFixture(t)
		if unattended {
			r.Unattended()
		} else {
			// Attended, a locked vault without a process asks; that path is not what this test is about.
			r.passphrase = func(string) (string, error) { return "", vault.ErrNoTerminal }
		}
		ctx := throughWiki()

		var locked *VaultLockedError
		if _, err := r.Resolve(ctx, credName, vaultCred(), role); !errors.As(err, &locked) {
			t.Fatalf("Resolve() without a vault process = %v, want *VaultLockedError", err)
		}
		if err := r.Usable(ctx, wikiConnection()); !errors.As(err, &locked) {
			t.Errorf("Usable() without a vault process = %v, want *VaultLockedError", err)
		}

		s := startProcess(t, dir, nil)
		got, sealed, err := resolvedInProcess(t, dir, wikiConnection(), role)
		if err != nil || got.Source != SourceVault || got.Secret != canaryVault || !sealed || !got.Sealed {
			t.Fatalf("Resolve() in the vault process = %+v, %v, want the vault to deliver it sealed", got, err)
		}
		if got, err := r.Resolve(ctx, credName, vaultCred(), role); !errors.As(err, &locked) || got.Secret != "" {
			t.Fatalf("Resolve() outside the vault process = %+v, %v, want *VaultLockedError", got, err)
		}
		if err := r.Usable(ctx, wikiConnection()); err != nil {
			t.Errorf("Usable() with a vault process = %v", err)
		}
		wantTold(t, r, dir)
		if state, _ := r.vault.State(); state != vault.StateLocked {
			t.Errorf("the resolver's vault is %s, want it still locked in this process", state)
		}

		_ = s.Close()
		if _, err := r.Resolve(ctx, credName, vaultCred(), role); !errors.As(err, &locked) {
			t.Fatalf("Resolve() after the process locked = %v, want *VaultLockedError", err)
		}
	}
}

// A process at the vault's socket that cannot prove it holds this vault's key is an error of its own. It
// is never answered by asking for the passphrase, and it is told nothing, the credential name included.
// 'qconnect vault lock' ends it.
func TestResolveRefusesAVaultProcessWithAnotherKey(t *testing.T) {
	r, dir := processFixture(t)
	other, err := kitvault.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	startProcess(t, dir, other)

	_, err = r.Resolve(throughWiki(), credName, vaultCred(), role)
	var process *VaultProcessError
	var peer *vaultproc.PeerError
	if !errors.As(err, &process) || !errors.Is(err, vaultproc.ErrRefused) || !errors.As(err, &peer) {
		t.Fatalf("Resolve() = %v, want *VaultProcessError refusing the process", err)
	}
	if !strings.Contains(err.Error(), "'qconnect vault lock'") || strings.Contains(err.Error(), canaryVault) {
		t.Errorf("Resolve() error = %q, want how to end the process and no secret", err)
	}
	// Listed as locked, the connection would send the user to unlock a vault that is unlocked already.
	if err := r.Usable(context.Background(), wikiConnection()); !errors.As(err, new(*VaultProcessError)) ||
		!errors.Is(err, vaultproc.ErrRefused) {
		t.Errorf("Usable() with a process that fails the check = %v, want *VaultProcessError for ErrRefused", err)
	}
}

// A request that has already run out of time asks no vault process and no terminal.
func TestResolveFromTheVaultProcessEndsWithTheRequest(t *testing.T) {
	r, dir := processFixture(t)
	startProcess(t, dir, nil)
	ctx, cancel := context.WithCancel(throughWiki())
	cancel()
	_, err := r.Resolve(ctx, credName, vaultCred(), role)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Resolve() with an ended request = %v, want context.Canceled", err)
	}
}

// A window that locks itself between its check and its read gets no secret from the vault process that still runs.
func TestAWindowThatLockedItselfFindsTheVaultLocked(t *testing.T) {
	_, dir := processFixture(t)
	startProcess(t, dir, nil)
	v := vault.New(dir)
	if _, err := v.Unlock(processPassphrase); err != nil {
		t.Fatal(err)
	}
	r := NewWith(func(string) string { return "" }, nil, nil, &redact.Redactor{}).WithVault(v, nil)
	r.process = true
	if r.RunsInVaultProcess(wikiConnection(), nil) {
		t.Error("a window that holds the vault has the vault process run its tests")
	}
	if got, err := r.Resolve(throughWiki(), credName, vaultCred(), role); err != nil || got.Secret != canaryVault {
		t.Fatalf("Resolve() = %+v, %v", got, err)
	}
	v.Forget()
	if got, err := r.Resolve(throughWiki(), credName, vaultCred(), role); !errors.As(err, new(*VaultLockedError)) || got.Secret != "" {
		t.Errorf("Resolve() after the lock = %+v, %v, want *VaultLockedError", got, err)
	}
}

// The vault process uses a secret only for the connection the vault approved, as approved, the same way a vault unlocked
// in this process does, and tells nobody else that it is there; an approval given later takes effect at once.
func TestVaultProcessNeedsApproval(t *testing.T) {
	r, dir := processFixture(t)
	r.Unattended()
	startProcess(t, dir, nil)
	ctx := context.Background()

	if got, _, err := resolvedInProcess(t, dir, wikiConnection(), role); err != nil || got.Secret != canaryVault {
		t.Fatalf("Resolve() through the approved connection = %+v, %v", got, err)
	}
	if err := r.Usable(ctx, wikiConnection()); err != nil {
		t.Errorf("Usable() of the approved connection = %v", err)
	}
	for name, change := range scopeChanges() {
		changed := wikiConnection()
		change(changed)
		_, outside := r.Resolve(ForConnection(ctx, changed), credName, vaultCred(), role)
		_, _, inside := resolvedInProcess(t, dir, changed, role)
		var approval *ApprovalRequiredError
		for where, err := range map[string]error{"outside": outside, "inside": inside} {
			if !errors.As(err, &approval) || approval.Connection != "wiki" || strings.Contains(err.Error(), canaryVault) {
				t.Errorf("Resolve() %s the process with a changed %s = %v, want *ApprovalRequiredError without the secret", where, name, err)
			}
		}
		if err := r.Usable(ctx, changed); !errors.As(err, &approval) {
			t.Errorf("Usable() with a changed %s = %v, want *ApprovalRequiredError", name, err)
		}
	}
	if _, err := r.Resolve(ctx, credName, vaultCred(), role); !errors.As(err, new(*ApprovalRequiredError)) {
		t.Errorf("Resolve() without a connection = %v, want *ApprovalRequiredError", err)
	}
}

// An approval given while the vault process runs lets the changed connection through at once, and ends the one before.
func TestVaultProcessFollowsAnApproval(t *testing.T) {
	_, dir := processFixture(t)
	startProcess(t, dir, nil)
	changed := wikiConnection()
	changed.Effects = append(changed.Effects, config.EffectCreate)
	v := vault.New(dir)
	if _, err := v.Unlock(processPassphrase); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	if err := v.Approve([]vault.Scope{ScopeOf(changed)}); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
	if got, _, err := resolvedInProcess(t, dir, changed, role); err != nil || got.Secret != canaryVault {
		t.Fatalf("Resolve() after the approval = %+v, %v", got, err)
	}
	if _, _, err := resolvedInProcess(t, dir, wikiConnection(), role); !errors.As(err, new(*ApprovalRequiredError)) {
		t.Errorf("Resolve() through the scope approved before = %v, want *ApprovalRequiredError", err)
	}
}
