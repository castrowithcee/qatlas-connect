//go:build linux

package secret

import (
	"context"
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// forwardedInProcess is what a call through resolved gets of the forward credential ref in the vault process.
func forwardedInProcess(t *testing.T, dir string, resolved *config.Resolved, ref ForwardRef) (fields map[string]string, err error) {
	t.Helper()
	inVaultProcess(t, dir, func(ctx context.Context, r *Resolver) {
		fields, err = r.ResolveForwarded(r.ForConnection(ctx, resolved), ref)
	})
	return fields, err
}

// lockedForwardVault is a locked vault that approved resolved, with the resolver of a server over it and its directory.
func lockedForwardVault(t *testing.T, resolved *config.Resolved) (*Resolver, string) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	dir := t.TempDir()
	v := vault.New(dir)
	if err := v.Set(credName, role, canaryVault, func(string) (string, error) { return processPassphrase, nil }); err != nil {
		t.Fatal(err)
	}
	for field, value := range map[string]string{"user": fwdUser, "pass": fwdPass} {
		if err := v.Set("shared", field, value, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Approve([]vault.Scope{ScopeOf(resolved)}); err != nil {
		t.Fatal(err)
	}
	ask := func(string) (string, error) {
		t.Errorf("the passphrase was asked for")
		return "", vault.ErrNoTerminal
	}
	r := NewWith(nil, nil, nil, &redact.Redactor{}).WithVault(vault.New(dir), ask)
	r.process = true
	r.Unattended()
	return r, dir
}

// A call in the vault process gets a forward credential through the connection that releases it and was approved so.
// Outside the process the vault stays locked.
func TestResolveForwardedInTheVaultProcess(t *testing.T) {
	resolved := releasingConnection("wiki", "user", "pass")
	ref := sharedRef(resolved)
	r, dir := lockedForwardVault(t, resolved)
	ctx := ForConnection(context.Background(), resolved)
	outside := func(when string) {
		t.Helper()
		if got, err := r.ResolveForwarded(ctx, ref); !errors.As(err, new(*VaultLockedError)) || len(got) != 0 {
			t.Fatalf("ResolveForwarded() %s = %v, want *VaultLockedError", when, err)
		}
	}
	if err := r.UsableForwarded(context.Background(), resolved, ref); !errors.As(err, new(*VaultLockedError)) {
		t.Fatalf("UsableForwarded() without a vault process = %v, want *VaultLockedError", err)
	}
	outside("without a vault process")

	startProcess(t, dir, nil)
	got, err := forwardedInProcess(t, dir, resolved, ref)
	if err != nil || got["user"] != fwdUser || got["pass"] != fwdPass {
		t.Fatalf("ResolveForwarded() in the process = %v, want both fields", err)
	}
	outside("beside the process")
	if err := r.UsableForwarded(context.Background(), resolved, ref); err != nil {
		t.Errorf("UsableForwarded() with the process = %v, want nil", err)
	}
}

// Through any other connection a forward credential is refused, in the vault process and outside it alike.
func TestForwardedRefusalsWithAVaultProcess(t *testing.T) {
	resolved := releasingConnection("wiki", "user", "pass")
	ref := sharedRef(resolved)
	r, dir := lockedForwardVault(t, resolved)
	startProcess(t, dir, nil)
	other, changed := releasingConnection("other", "user", "pass"), releasingConnection("wiki", "user", "pass", "key")
	if err := r.UsableForwarded(context.Background(), other, ref); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Errorf("UsableForwarded() for another connection = %v, want ErrApprovalRequired", err)
	}
	for name, test := range map[string]struct {
		connection *config.Resolved
		ref        ForwardRef
	}{"another connection": {other, ref}, "no release": {wikiConnection(), ref}, "changed fields": {changed, sharedRef(changed)}} {
		if _, err := forwardedInProcess(t, dir, test.connection, test.ref); !errors.Is(err, vault.ErrApprovalRequired) {
			t.Errorf("%s: ResolveForwarded() in the process = %v, want ErrApprovalRequired", name, err)
		}
		ctx := ForConnection(context.Background(), test.connection)
		if _, err := r.ResolveForwarded(ctx, test.ref); !errors.Is(err, vault.ErrApprovalRequired) {
			t.Errorf("%s: ResolveForwarded() outside the process = %v, want ErrApprovalRequired", name, err)
		}
	}

	// Its own credential was moved by hand and left its entry in the vault, so the approval still fits. Such a call runs
	// outside the process, which has no secret for it.
	outside := releasingConnection("wiki", "user", "pass")
	outside.Secrets.Type = config.CredentialTypeEnv
	var refused *ApprovalRequiredError
	if _, err := r.ResolveForwarded(ForConnection(context.Background(), outside), ref); !errors.As(err, &refused) ||
		refused.OwnOutside != credName {
		t.Errorf("ResolveForwarded() with the own credential outside the vault = %v, want it named", err)
	}
}
