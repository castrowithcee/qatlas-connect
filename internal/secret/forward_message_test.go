package secret

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// failingStore is a credential store that answers every read with err.
type failingStore struct{ err error }

func (s failingStore) Get(context.Context, string) (string, error) { return "", s.err }
func (s failingStore) Set(string, string) error                    { return s.err }
func (s failingStore) Delete(string) error                         { return s.err }

func TestMissingForwardFieldNamesNoVariable(t *testing.T) {
	set := func(string) string { return "from-env-value" }
	resolved := releasingConnection("wiki", "user", "pass")
	bound := ForConnection(context.Background(), resolved)
	v := vault.New(t.TempDir())
	if err := v.Set(credName, role, canaryVault, offeringPassphrase("s3cret")); err != nil {
		t.Fatal(err)
	}
	if err := v.Approve([]vault.Scope{ScopeOf(resolved)}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, storage, want string
		resolver            *Resolver
	}{
		{"vault without the entry", config.CredentialTypeVault, "store it in the vault with 'qconnect credential set shared user'",
			NewWith(set, nil, nil, nil).WithVault(v, nil)},
		{"keyring without the entry", config.CredentialTypeKeyring,
			"store it in the system keyring with 'qconnect credential set shared user'",
			NewWith(set, failingStore{ErrNoEntry}, nil, nil)},
		{"locked keyring", config.CredentialTypeKeyring, StoreAdvice(StoreLocked, runtime.GOOS),
			NewWith(set, failingStore{ErrLocked}, nil, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.resolver.ResolveForwarded(bound, ForwardRef{Name: "shared", Cred: forwardCred(tc.storage)})
			if !errors.As(err, new(*MissingSecretError)) || !strings.HasSuffix(err.Error(), tc.want) {
				t.Fatalf("ResolveForwarded() = %v, want it to end with %q", err, tc.want)
			}
			if strings.Contains(err.Error(), DerivedEnvName("shared", "user")) {
				t.Errorf("the message names a variable that is never read: %v", err)
			}
		})
	}
}

func TestForwardFieldNamesWhyTheVaultCannotBeRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the mode does not govern access on Windows")
	}
	dir := t.TempDir()
	v := vault.New(dir)
	if err := v.Set("shared", "user", "stored-value", offeringPassphrase("s3cret")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(v.Dir(), "secrets.age"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := NewWith(nil, nil, nil, nil).WithVault(vault.New(dir), offeringPassphrase("s3cret")).ResolveForwarded(context.Background(),
		ForwardRef{Name: "shared", Cred: forwardCred(config.CredentialTypeVault)})
	var open *vault.PermissionError
	if !errors.As(err, &open) || !strings.Contains(err.Error(), open.Error()) {
		t.Fatalf("ResolveForwarded() = %v, want the cause", err)
	}
	if strings.Contains(err.Error(), "credential set") || strings.Contains(err.Error(), "stored-value") {
		t.Errorf("the message advises storing the secret again or carries a value: %v", err)
	}
}
