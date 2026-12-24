package cli

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// callsInVault is set while a test runs with its tool calls in a vault process: the fixtures then keep their
// credentials in an encrypted vault (see vaulted and callSecrets).
var callsInVault bool

// vaultCalls counts the calls the vault processes of vaulted ran.
var vaultCalls atomic.Int32

// withCallsInVault switches the calls of a test to a vault process that serves from the test's own process.
func withCallsInVault(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	t.Setenv(secret.StoreSelector, secret.StoreNone)
	for _, set := range []*bool{&callsInVault, &invokeInVaultProcess, &vaultProcessSupported} {
		original := *set
		*set = true
		t.Cleanup(func() { *set = original })
	}
}

// callSecrets is the resolver of a call with the configuration at path: one that finds nothing, or while
// callsInVault the one a run builds.
func callSecrets(path string, red *redact.Redactor) *secret.Resolver {
	if callsInVault {
		if r, err := secret.New(filepath.Dir(path), red); err == nil {
			return r
		}
	}
	return secret.NewWith(nil, nil, nil, red)
}

// callLimit is limit, or while callsInVault a longer one within which a call surely reaches the vault process.
func callLimit(limit time.Duration) time.Duration {
	if callsInVault {
		return 500 * time.Millisecond
	}
	return limit
}

// vaultFixture is what a call names by the path of its configuration: the registry, and the configuration itself
// where no file holds it.
type vaultFixture struct {
	registry *capability.Registry
	cfg      *config.Config
}

// vaultFixtures holds the vaultFixture of every configuration a vault process runs calls for, by path.
var vaultFixtures sync.Map

// loadVaultFixture stands in for the configuration a vault process loads for a call.
func loadVaultFixture(path string) (*capability.Registry, *config.Config, error) {
	vaultCalls.Add(1)
	value, ok := vaultFixtures.Load(path)
	if !ok {
		return nil, nil, fmt.Errorf("no fixture for %s", path)
	}
	fixture := value.(vaultFixture)
	if fixture.cfg != nil {
		return fixture.registry, fixture.cfg, nil
	}
	cfg, err := config.Load(path, fixture.registry)
	return fixture.registry, cfg, err
}

// vaulted leaves a fixture as it is unless callsInVault is set. Then the credentials of the configuration at path
// move to an encrypted vault, with the values of the variables an env credential names, and a vault process serves
// it that runs calls with registry; a client that asks it for a secret fails the test. A second call for the same path only replaces the registry.
func vaulted(t *testing.T, registry *capability.Registry, path string) string {
	t.Helper()
	if !callsInVault {
		return path
	}
	if _, served := vaultFixtures.Swap(path, vaultFixture{registry: registry}); served {
		return path
	}
	t.Cleanup(func() { vaultFixtures.Delete(path) })
	store := config.NewStore(path, registry)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	v := seedEncryptedVault(t, filepath.Dir(path), "unused", "token-id", canaryVault, "s3cret-phrase")
	for name, credential := range cfg.Credentials {
		for role, variable := range credential.Values {
			if err := v.Set(name, role, cmp.Or(os.Getenv(variable), "unused"), nil); err != nil {
				t.Fatal(err)
			}
		}
		credential.Type, credential.Values = config.CredentialTypeVault, nil
		cfg.Credentials[name] = credential
	}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	approveFixture(t, v, registry, path)
	wantNoSecretAsked(t, serveCalls(t, v))
	return path
}

// approveFixture approves the connections of the configuration at path in the unlocked vault v.
func approveFixture(t *testing.T, v *vault.Vault, registry *capability.Registry, path string) {
	t.Helper()
	cfg, err := config.Load(path, registry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Approve(cfg, v, nil); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
}

// serveCalls serves the unlocked vault v from this process, running the calls of vaultFixtures. It counts the
// secrets clients ask for.
func serveCalls(t *testing.T, v *vault.Vault) *atomic.Int32 {
	t.Helper()
	_, asked := serveCallsWith(t, v, vaultproc.ServerOptions{})
	return asked
}

// serveCallsWith is serveCalls with the times of opts.
func serveCallsWith(t *testing.T, v *vault.Vault, opts vaultproc.ServerOptions) (*vaultproc.Server, *atomic.Int32) {
	t.Helper()
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() = %v", err)
	}
	asked := &atomic.Int32{}
	opts.KeepLog, opts.RetentionDays, opts.Execute = true, 90, executeInvokes(loadVaultFixture)
	opts.OnRequest = func(op string) {
		if op == "get" {
			asked.Add(1)
		}
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, opts)
	if err != nil {
		t.Fatalf("NewServer() = %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, asked
}

// wantNoSecretAsked fails the test at its end when a client asked the vault process for a secret.
func wantNoSecretAsked(t *testing.T, asked *atomic.Int32) {
	t.Helper()
	t.Cleanup(func() {
		if n := asked.Load(); n != 0 {
			t.Errorf("clients asked the vault process for %d secrets, want none to leave it", n)
		}
	})
}
