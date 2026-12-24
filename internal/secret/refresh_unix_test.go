//go:build linux || darwin

package secret

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// refreshProcess builds an encrypted vault in a fresh temporary directory holding the refresh token of
// credName, approved for wikiConnection, and serves it from this test process the way 'qconnect vault
// unlock' hands it to a vault process, writing and logging like one. It returns the vault directory and a
// function that locks the process.
func refreshProcess(t *testing.T) (string, func()) {
	t.Helper()
	vault.LowerWorkFactorForTests()
	t.Setenv("XDG_RUNTIME_DIR", shortRuntimeDir(t))
	dir := t.TempDir()
	v := vault.New(dir)
	if err := v.Set(credName, config.RoleRefreshToken, refreshOld, askRefreshPass); err != nil {
		t.Fatal(err)
	}
	approveWiki(t, v)
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	s, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{KeepLog: true, RetentionDays: 90,
		Tokens: true, Execute: runCallBody(dir)})
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	lock := func() { once.Do(func() { _ = s.Close() }) }
	t.Cleanup(lock)
	return dir, lock
}

// storedInProcess stores a rotated refresh token in a call through resolved, as the vault process runs it.
func storedInProcess(t *testing.T, dir string, resolved *config.Resolved, old, rotated string) (stored string, err error) {
	t.Helper()
	inVaultProcess(t, dir, func(ctx context.Context, r *Resolver) {
		stored, err = r.StoreRefreshToken(r.ForConnection(ctx, resolved), credName, vaultCred(), SourceVault, old, rotated)
	})
	return stored, err
}

func processLog(t *testing.T, dir string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, vault.DirName, "logs", "*.jsonl"))
	var text strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text.Write(data)
	}
	return text.String()
}

// A call in the vault process writes the rotated refresh token for the approved connection, and the next one reads it; a
// connection the vault has not approved as it is now is refused. Outside the process the write fails with the error of a
// locked vault, whether a process holds the vault or not. The process logs each write without a value.
func TestStoreRefreshTokenInTheVaultProcess(t *testing.T) {
	dir, lock := refreshProcess(t)
	stored, err := storedInProcess(t, dir, wikiConnection(), refreshOld, refreshRotated)
	if err != nil || stored != refreshRotated {
		t.Fatalf("StoreRefreshToken() = %q, %v, want the rotated value stored", stored, err)
	}
	got, _, err := resolvedInProcess(t, dir, wikiConnection(), config.RoleRefreshToken)
	if err != nil || got.Secret != refreshRotated {
		t.Fatalf("Resolve() after the write = %q, %v, want the rotated value", got.Secret, err)
	}

	changed := wikiConnection()
	changed.Effects = []config.Effect{config.EffectRead, config.EffectDelete}
	_, err = storedInProcess(t, dir, changed, refreshRotated, refreshOther)
	var approval *ApprovalRequiredError
	if !errors.As(err, &approval) {
		t.Fatalf("StoreRefreshToken() for a changed connection = %v, want *ApprovalRequiredError", err)
	}
	noValueIn(t, "the refusal", err.Error())

	r := NewWith(nil, nil, nil, &redact.Redactor{}).WithVault(vault.New(dir), nil)
	r.process = true
	for _, when := range []string{"beside the process", "after the lock"} {
		_, err = r.StoreRefreshToken(throughWiki(), credName, vaultCred(), SourceVault, refreshRotated, refreshOther)
		if !errors.As(err, new(*VaultLockedError)) {
			t.Fatalf("StoreRefreshToken() %s = %v, want *VaultLockedError", when, err)
		}
		lock()
	}
	if value := storedRefresh(t, dir, askRefreshPass); value != refreshRotated {
		t.Fatalf("vault holds %q, want the one write that was allowed", value)
	}
	log := processLog(t, dir)
	for _, want := range []string{`"connection":"wiki","effect":"update","result":"success"`,
		`"connection":"wiki","effect":"update","result":"approval-required"`} {
		if !strings.Contains(log, want) {
			t.Errorf("log = %s, want %s", log, want)
		}
	}
	noValueIn(t, "the log", log)
}

// Calls that redeemed the same refresh token store their rotations at the same time in the vault process: one wins,
// and every other one gets the winner's value, so none loses a token.
func TestStoreRefreshTokenParallelCallsInTheVaultProcess(t *testing.T) {
	dir, _ := refreshProcess(t)
	const runs = 4
	stored := make([]string, runs)
	errs := make([]error, runs)
	var wg sync.WaitGroup
	for i := 0; i < runs; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stored[i], errs[i] = storedInProcess(t, dir, wikiConnection(), refreshOld, fmt.Sprintf("synthetic-refresh-run-%d", i))
		}(i)
	}
	wg.Wait()
	winner := storedRefresh(t, dir, askRefreshPass)
	if winner == refreshOld {
		t.Fatal("no run stored its rotation")
	}
	for i := range stored {
		if errs[i] != nil || stored[i] != winner {
			t.Errorf("run %d = %q, %v, want the winner's value %q", i, stored[i], errs[i], winner)
		}
	}
	if n := strings.Count(processLog(t, dir), `"effect":"update","result":"success"`); n != 1 {
		t.Errorf("successful writes logged = %d, want 1", n)
	}
}
