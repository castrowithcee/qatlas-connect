package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const (
	// callerCanary marks a secret only the caller of a vault process has.
	callerCanary = "canary-of-the-caller"
	echoPath     = "echo.pages.get"
	echoChange   = "echo.secrets.update"
)

// countingStore is a system credential store that counts how often it is read.
type countingStore struct {
	*secret.MemoryStore
	reads atomic.Int32
}

func (s *countingStore) Get(ctx context.Context, key string) (string, error) {
	s.reads.Add(1)
	return s.MemoryStore.Get(ctx, key)
}

// lentStore holds the forward credential of the fixture that is not in the vault.
func lentStore(t *testing.T) *countingStore {
	t.Helper()
	store := &countingStore{MemoryStore: secret.NewMemoryStore()}
	if err := store.Set(secret.StoreKey("lent", "user"), "lent-"+callerCanary); err != nil {
		t.Fatal(err)
	}
	return store
}

// run runs one command with store in place of the system credential store.
func (f *echoFixture) run(t *testing.T, store secret.Store, args ...string) (int, string, string) {
	t.Helper()
	red := &redact.Redactor{}
	secrets, err := secret.New(filepath.Dir(f.path), red)
	if err != nil {
		t.Fatal(err)
	}
	return runOptions(t, f.registry, &Options{Redactor: red, Secrets: secrets.WithStore(store)},
		append(args, "--config", f.path)...)
}

type whereCase struct {
	name, connection, tool string
	// args follow the command, and variables are the roles a variable sets for the credential kept.
	args, variables []string
	// ran, asked and read count the calls in the vault process, the secrets clients asked it for, and the reads of
	// the system credential store.
	ran, asked, read int32
	sent             string
}

// The vault process runs exactly the calls that need a secret of the vault. What only the caller has goes with
// the call, and a call that needs nothing of the vault, or is asked to open a file, stays in the caller.
func TestOnlyVaultCredentialsRunInTheVaultProcess(t *testing.T) {
	f := newEchoFixture(t)
	t.Setenv("ECHO_TEST_TOKEN", "env-"+callerCanary)
	t.Setenv(secret.DerivedEnvName("ring", "token"), "ring-"+callerCanary)
	both := []string{"token", "second"}
	naming := func(ref string) []string { return []string{"--confirm", "--arg", "secret=" + ref} }
	cases := []whereCase{
		{name: "vault", connection: "kept", tool: echoPath, ran: 1, sent: canaryVault},
		{name: "vault over a local file", connection: "kept", tool: "echo.files.get", asked: 2, sent: canaryVault},
		{name: "one variable", connection: "kept", tool: echoPath, variables: both[:1], ran: 1, sent: "token-" + callerCanary},
		{name: "the optional variable", connection: "kept", tool: echoPath, variables: both[1:], ran: 1,
			sent: canaryVault + " second-" + callerCanary},
		{name: "every variable", connection: "kept", tool: echoPath, variables: both,
			sent: "token-" + callerCanary + " second-" + callerCanary},
		{name: "a released secret not named", connection: "forwarding", tool: echoPath, ran: 1, sent: canaryVault},
		{name: "a secret of the vault", connection: "forwarding", tool: echoChange, args: naming("shared"), ran: 1,
			sent: canaryVault + " " + canaryShared},
		{name: "a secret of the keyring", connection: "forwarding", tool: echoChange, args: naming("lent"), ran: 1, read: 1,
			sent: canaryVault + " lent-" + callerCanary},
		{name: "every variable and a secret of the vault", connection: "forwarding", tool: echoChange, args: naming("shared"),
			variables: both, ran: 1, sent: "token-" + callerCanary + " second-" + callerCanary + " " + canaryShared},
		{name: "every variable and a secret of the keyring", connection: "forwarding", tool: echoChange, args: naming("lent"),
			variables: both, read: 1, sent: "token-" + callerCanary + " second-" + callerCanary + " lent-" + callerCanary},
		{name: "keyring", connection: "ring", tool: echoPath, read: 1, sent: "ring-" + callerCanary},
		{name: "environment", connection: "environment", tool: echoPath, sent: "env-" + callerCanary},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { f.checkWhere(t, tt) })
	}
	if entries, _ := logEntries(t, filepath.Dir(f.path)); len(entries) != len(cases) {
		t.Errorf("%d log entries, want one of each of the %d calls", len(entries), len(cases))
	}
}

func (f *echoFixture) checkWhere(t *testing.T, tt whereCase) {
	for _, role := range tt.variables {
		t.Setenv(secret.DerivedEnvName("kept", role), role+"-"+callerCanary)
	}
	store := lentStore(t)
	ran, asked, requests := vaultCalls.Load(), f.asked.Load(), f.requests.Load()
	code, stdout, stderr := f.run(t, store, append([]string{"invoke", tt.tool, "--connection", tt.connection}, tt.args...)...)
	want := strings.TrimSpace("sent " + strings.Repeat("[redacted] ", strings.Count(tt.sent, " ")+1))
	if code != exitOK || !strings.Contains(stdout, `"`+want+`"`) || f.requests.Load() != requests+1 {
		t.Fatalf("exit %d, stdout %q, stderr %q, want %q after one request", code, stdout, stderr, want)
	}
	if sent := f.sent.Load(); sent != tt.sent {
		t.Errorf("the provider got %q, want %q", sent, tt.sent)
	}
	if got := [3]int32{vaultCalls.Load() - ran, f.asked.Load() - asked, store.reads.Load()}; got != [3]int32{tt.ran, tt.asked, tt.read} {
		t.Errorf("calls in the vault process, secrets asked for and keyring reads = %v, want %v", got, [3]int32{tt.ran, tt.asked, tt.read})
	}
	if entries, _ := logEntries(t, filepath.Dir(f.path)); len(entries) == 0 ||
		entries[len(entries)-1].Connection != tt.connection || entries[len(entries)-1].Result != "success" {
		t.Errorf("log entries = %+v, want the call last", entries)
	}
}

// The caller reads the system credential store only for a confirmed call that names a secret of it, and a store
// that does not deliver ends the call before the vault process gets it.
func TestCallerReadsAForwardedSecretOnlyOnceConfirmed(t *testing.T) {
	f := newEchoFixture(t)
	store := lentStore(t)
	change := []string{"invoke", echoChange, "--connection", "forwarding", "--arg"}
	if _, _, stderr := f.run(t, store, append(change, "secret=lent")...); !strings.Contains(stderr, "confirmation-required") {
		t.Errorf("without a confirmation = %q", stderr)
	}
	if code, _, stderr := f.run(t, store, append(change, "secret=shared", "--confirm")...); code != exitOK {
		t.Errorf("another secret = %q", stderr)
	}
	if n := store.reads.Load(); n != 0 {
		t.Errorf("%d reads of the system credential store, want none", n)
	}
	ran := vaultCalls.Load()
	store.Fail(errors.New("synthetic failure"))
	if code, _, stderr := f.run(t, store, append(change, "secret=lent", "--confirm")...); code == exitOK ||
		!strings.Contains(stderr, "credentials.lent") || vaultCalls.Load() != ran {
		t.Errorf("a store that fails = %d %q after %d calls, want it told before the call", code, stderr, vaultCalls.Load()-ran)
	}
}

// changeOf is a confirmed change that names the forward credential ref.
func changeOf(ref string) application.InvokeRequest {
	arguments, _ := json.Marshal(map[string]string{"secret": ref})
	return application.InvokeRequest{Operation: echoChange, Connection: "forwarding", Confirmed: true, Arguments: arguments}
}

// The vault process takes a value only where its own configuration names it for the call; every other one ends the
// call before the provider.
func TestVaultProcessTakesOnlyValuesOfItsConnection(t *testing.T) {
	f := newEchoFixture(t)
	read := application.InvokeRequest{Operation: echoPath, Connection: "forwarding", Arguments: json.RawMessage(`{}`)}
	forwarded := func(name, field, value string) secret.CallerValues {
		return secret.CallerValues{Forwarded: map[string]map[string]string{name: {field: value}}}
	}
	own := func(role, value string) secret.CallerValues {
		return secret.CallerValues{Own: map[string]string{role: value}}
	}
	for name, tt := range map[string]struct {
		request application.InvokeRequest
		values  secret.CallerValues
	}{
		"an unknown role":                {read, own("admin", callerCanary)},
		"an empty value":                 {read, own("token", "")},
		"a forward credential not named": {read, forwarded("lent", "user", callerCanary)},
		"another forward credential":     {changeOf("shared"), forwarded("lent", "user", callerCanary)},
		"a secret the vault holds":       {changeOf("shared"), forwarded("shared", "user", callerCanary)},
		"its own credential":             {changeOf("lent"), forwarded("kept", "token", callerCanary)},
		"an unknown credential":          {changeOf("lent"), forwarded("other", "user", callerCanary)},
		"an unknown field":               {changeOf("lent"), forwarded("lent", "admin", callerCanary)},
	} {
		got := f.sendWith(t, f.path, tt.request, tt.values)
		if got.Err == nil || string(codeFor(got.Err)) != "runtime" || !strings.Contains(got.Err.Error(), "does not take") {
			t.Errorf("%s: %v, want it refused", name, got.Err)
		}
	}
	if n := f.requests.Load(); n != 0 {
		t.Errorf("%d requests to the provider, want none", n)
	}
	if got := f.sendWith(t, f.path, changeOf("lent"), forwarded("lent", "user", callerCanary)); got.Err != nil ||
		f.sent.Load() != canaryVault+" "+callerCanary {
		t.Errorf("a value of the call = %v, sent %q, want it used", got.Err, f.sent.Load())
	}
	if got := f.sendWith(t, f.path, changeOf("lent"), secret.CallerValues{}); got.Err == nil || f.requests.Load() != 1 {
		t.Errorf("a missing value = %v, want an error before the provider", got.Err)
	}
}

// Values of the caller replace no approval, not even all of them, and are replaced in errors like those of the vault.
func TestValuesOfTheCallerNeedTheApproval(t *testing.T) {
	f := newEchoFixture(t)
	values := secret.CallerValues{Own: map[string]string{"token": callerCanary, "second": callerCanary}}
	refusing := application.InvokeRequest{Operation: echoPath, Connection: "kept", Arguments: json.RawMessage(`{"refuse":true}`)}
	if got := f.sendWith(t, f.path, refusing, values); got.Err == nil ||
		!strings.Contains(got.Err.Error(), "refused [redacted] [redacted]") {
		t.Errorf("an error of the provider = %v, want it without the values", got.Err)
	}
	lent := secret.CallerValues{Own: values.Own, Forwarded: map[string]map[string]string{"lent": {"user": callerCanary}}}
	check := func(name string) {
		t.Helper()
		requests := f.requests.Load()
		for _, call := range []struct {
			request application.InvokeRequest
			values  secret.CallerValues
		}{{refusing, values}, {changeOf("lent"), lent}} {
			got := f.sendWith(t, f.path, call.request, call.values)
			if got.Err == nil || string(codeFor(got.Err)) != "approval-required" || f.requests.Load() != requests {
				t.Errorf("%s, %s: %v after %d requests, want approval-required before the provider", name,
					call.request.Connection, got.Err, f.requests.Load()-requests)
			}
		}
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(data), "https://echo.example.invalid", "https://moved.example.invalid", 1)
	if err := os.WriteFile(f.path, []byte(moved), 0o600); err != nil {
		t.Fatal(err)
	}
	check("a changed address")
	approveFixture(t, f.vault, f.registry, f.path)
	if n, err := f.vault.Revoke([]string{"kept", "forwarding"}); err != nil || n != 2 {
		t.Fatalf("Revoke() = %d, %v", n, err)
	}
	check("a withdrawn approval")
}

// An access token obtained with a value of one caller serves the calls that bring the same value, and no other.
func TestVaultProcessKeepsTokensOfCallersApart(t *testing.T) {
	registry, grants, path := rotatingFixture(t)
	call := func(name string, want int32) {
		t.Helper()
		if code, _, stderr := runRegistry(t, registry, "invoke", "tokens.items.get", "--config", path); code != exitOK {
			t.Fatalf("%s: exit %d, stderr %q", name, code, stderr)
		}
		if n := grants.Load(); n != want {
			t.Errorf("%s: %d grants, want %d", name, n, want)
		}
	}
	t.Run("with a variable", func(t *testing.T) {
		t.Setenv(secret.DerivedEnvName("login", config.RoleRefreshToken), "first-refresh-token")
		call("first", 1)
		call("again", 1)
	})
	call("without it", 2)
	call("without it again", 2)
}
