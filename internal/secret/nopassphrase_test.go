package secret

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Every access to a vault without a passphrase ends as a locked vault that names the missing passphrase, never
// as a missing secret, and a terminal is not asked for one. A variable still wins over it.
func TestVaultWithoutAPassphraseIsLockedForEveryAccess(t *testing.T) {
	dir := vaulttest.Unencrypted(t, t.TempDir(),
		vaulttest.Secret{Credential: credName, Role: role, Value: canaryVault},
		vaulttest.Secret{Credential: credName, Role: config.RoleRefreshToken, Value: canaryVault},
		vaulttest.Secret{Credential: "shared", Role: "user", Value: canaryVault})
	env := map[string]string{}
	r := NewWith(func(name string) string { return env[name] }, nil, nil, &redact.Redactor{}).
		WithVault(vault.New(dir), func(string) (string, error) { t.Error("the terminal was asked"); return "", nil })
	forward := ForwardRef{Name: "shared", Cred: forwardCred(config.CredentialTypeVault)}
	ctx := throughWiki()
	for name, access := range map[string]func() error{
		"resolve":           func() error { _, err := r.Resolve(ctx, credName, vaultCred(), role); return err },
		"resolve unbound":   func() error { _, err := r.Resolve(context.Background(), credName, vaultCred(), role); return err },
		"resolve no entry":  func() error { _, err := r.Resolve(ctx, credName, vaultCred(), "none"); return err },
		"resolve optional":  func() error { _, _, err := r.ResolveOptional(ctx, credName, vaultCred(), "none"); return err },
		"resolve forwarded": func() error { _, err := r.ResolveForwarded(ctx, forward); return err },
		"usable":            func() error { return r.Usable(ctx, wikiConnection()) },
		"usable forwarded":  func() error { return r.UsableForwarded(ctx, wikiConnection(), forward) },
		"delete":            func() error { return r.DeleteVault(credName, role) },
		"store refresh token": func() error {
			_, err := r.StoreRefreshToken(ctx, credName, vaultCred(), SourceVault, canaryVault, "synthetic-rotated")
			return err
		},
	} {
		err := access()
		var locked *VaultLockedError
		if !errors.As(err, &locked) || !locked.NoPassphrase || errors.As(err, new(*MissingSecretError)) {
			t.Errorf("%s = %v, want a VaultLockedError for the missing passphrase", name, err)
			continue
		}
		if msg := err.Error(); !strings.Contains(msg, "no passphrase yet") || !strings.Contains(msg, "'qconnect vault encrypt'") ||
			!strings.Contains(msg, "'qconnect tui'") || strings.Contains(msg, "vault unlock") || strings.Contains(msg, canaryVault) {
			t.Errorf("%s: message = %q", name, msg)
		}
	}
	if err := r.SetVault(credName, role, "synthetic-new", nil); !errors.Is(err, vault.ErrNoPassphrase) {
		t.Errorf("SetVault() = %v, want ErrNoPassphrase", err)
	}

	env[DerivedEnvName(credName, role)] = canaryEnv
	if got, err := r.Resolve(ctx, credName, vaultCred(), role); err != nil || got.Secret != canaryEnv || got.Source != SourceEnv {
		t.Errorf("Resolve() with a variable = %+v, %v, want the variable", got.Source, err)
	}
}

// A connection whose every role a variable delivers is usable beside a vault without a passphrase, one that
// lacks a single role is not, and a locked vault is reported as ever.
func TestUsableByVariablesBesideAVaultWithoutAPassphrase(t *testing.T) {
	env := map[string]string{}
	over := func(dir string) *Resolver {
		return NewWith(func(name string) string { return env[name] }, nil, nil, nil).WithVault(vault.New(dir), nil)
	}
	plain := over(vaulttest.Unencrypted(t, t.TempDir()))
	conn := wikiConnection()
	conn.SecretRoles = []string{role, "other"}
	unusable := func(r *Resolver) bool { return errors.As(r.Usable(t.Context(), conn), new(*VaultLockedError)) }

	env[DerivedEnvName(credName, role)] = canaryEnv
	if !unusable(plain) {
		t.Error("usable although a role has no variable")
	}
	env[DerivedEnvName(credName, "other")] = canaryEnv
	if unusable(plain) {
		t.Error("unusable although variables deliver every role")
	}
	if !unusable(over(encryptedWiki(t))) {
		t.Error("a locked vault is not reported")
	}
}
