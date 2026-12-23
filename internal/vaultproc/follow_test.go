//go:build linux || darwin

package vaultproc

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// countReads counts how often a vault process of this test reads the vault from here on.
func countReads(t *testing.T) *atomic.Int64 {
	t.Helper()
	original := readContents
	t.Cleanup(func() { readContents = original })
	var reads atomic.Int64
	readContents = func(dir string, key *kitvault.Key, earlier map[string]string) (vault.Contents, vault.FilesState, error) {
		reads.Add(1)
		return original(dir, key, earlier)
	}
	return &reads
}

// wantValue fails unless the process hands out want for the token of the credential scope reads.
func wantValue(t *testing.T, client *Client, scope vault.Scope, want string) {
	t.Helper()
	value, found, err := client.Get(withTimeout(t), scope.Credential, "token", scope)
	if err != nil || !found || value != want {
		t.Fatalf("Get() of %s = %q, %v, %v, want %q", scope.Credential, value, found, err, want)
	}
}

// wantRefused fails unless the process refuses scope its credential with want.
func wantRefused(t *testing.T, client *Client, scope vault.Scope, want error) {
	t.Helper()
	if value, found, err := client.Get(withTimeout(t), scope.Credential, "token", scope); !errors.Is(err, want) ||
		found || value != "" {
		t.Fatalf("Get() of %s = %q, %v, %v, want %v", scope.Credential, value, found, err, want)
	}
}

// A change written to the vault alone holds for the very next request: a secret stored, changed, renamed and
// removed, an approval given and withdrawn.
func TestProcessFollowsTheVaultOnDisk(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	wantValue(t, client, tv.scope, testSecret)

	done(t, tv.vault.Set("wiki", "token", "synthetic-changed", nil))
	wantValue(t, client, tv.scope, "synthetic-changed")

	crm := scopeOf("crm", "crm")
	done(t, tv.vault.Set("crm", "token", "synthetic-crm", nil))
	wantRefused(t, client, crm, vault.ErrApprovalRequired)
	done(t, tv.vault.Approve([]vault.Scope{crm}))
	wantValue(t, client, crm, "synthetic-crm")

	renamed := scopeOf("crm", "crm-reader")
	_, _, err := tv.vault.RenameCredential(vault.CredentialRename{From: "crm", To: "crm-reader", CredentialID: "c0ffee",
		Entry: true, Carry: []vault.ScopeRename{{Before: crm, After: renamed, ConnectionID: "conn-id"}}})
	done(t, err)
	wantValue(t, client, renamed, "synthetic-crm")
	if _, found, err := client.Get(withTimeout(t), "crm", "token", crm); err != nil || found {
		t.Fatalf("Get() under the former name = %v, %v, want not found", found, err)
	}

	_, err = tv.vault.Revoke([]string{"crm"})
	done(t, err)
	wantRefused(t, client, renamed, vault.ErrApprovalRequired)
	if err := client.Check(withTimeout(t), renamed); !errors.Is(err, vault.ErrApprovalRequired) {
		t.Fatalf("Check() after the approval was withdrawn = %v, want ErrApprovalRequired", err)
	}

	_, err = tv.vault.Delete("wiki", "token", nil)
	done(t, err)
	if _, found, err := client.Get(withTimeout(t), "wiki", "token", tv.scope); err != nil || found {
		t.Fatalf("Get() after the secret was removed = %v, %v, want not found", found, err)
	}
	// Stored again it is another entry, which the approval left behind does not cover.
	done(t, tv.vault.Set("wiki", "token", testSecret, nil))
	wantRefused(t, client, tv.scope, vault.ErrApprovalRequired)
}

// An approval an agent token gives holds for the next request, given through the process or beside it.
func TestProcessFollowsAnAgentToken(t *testing.T) {
	tv := newTestVault(t)
	token, err := tv.vault.CreateToken("agent", []string{"wiki"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	through, beside := tv.scope, tv.scope
	through.Connection, beside.Connection = "through", "beside"
	wantRefused(t, client, through, vault.ErrApprovalRequired)

	result, _, err := client.ApproveWithToken(withTimeout(t), token.Value, []vault.Scope{tv.scope, through}, nil, nil, nil)
	if err != nil || len(result.Changes) != 1 || !result.Changes[0].Approved {
		t.Fatalf("ApproveWithToken() = %+v, %v", result, err)
	}
	wantValue(t, client, through, testSecret)

	if _, err := tv.vault.ApproveWithTokenConnections(token.Value, []vault.Scope{tv.scope, through, beside}, nil, nil,
		nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	wantValue(t, client, beside, testSecret)
}

// What was stored while the vault was locked is served at the next request, and approves nothing. It can still be
// taken back, as after a change of the configuration that failed, and an unlock merges it.
func TestProcessTakesPendingEntries(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	wantValue(t, client, tv.scope, testSecret)
	locked := vault.New(tv.dir)
	undo, err := locked.SetUndoable("wiki", "token", "synthetic-taken-back", nil)
	done(t, err)
	wantValue(t, client, tv.scope, "synthetic-taken-back")
	done(t, undo())
	wantValue(t, client, tv.scope, testSecret)

	done(t, locked.Set("wiki", "token", "synthetic-queued", nil))
	done(t, locked.Set("crm", "token", "synthetic-crm", nil))
	wantValue(t, client, tv.scope, "synthetic-queued")
	crm := scopeOf("crm", "crm")
	wantRefused(t, client, crm, vault.ErrApprovalRequired)
	names, err := client.Names(withTimeout(t))
	if _, ok := names.Entries["crm"]; err != nil || !ok {
		t.Fatalf("Names() = %+v, %v, want the queued entry", names, err)
	}

	if merged, err := locked.Unlock(testPassphrase); err != nil || merged != 2 {
		t.Fatalf("Unlock() = %d, %v, want both entries merged", merged, err)
	}
	done(t, locked.Approve([]vault.Scope{crm}))
	wantValue(t, client, crm, "synthetic-crm")
	wantValue(t, client, tv.scope, "synthetic-queued")
}

// An unchanged vault is read once, whatever is asked of it. A file replaced by one of the same size and time,
// in place, is a change all the same.
func TestProcessReadsAnUnchangedVaultOnce(t *testing.T) {
	tv := newTestVault(t)
	file := filepath.Join(tv.vault.Dir(), "secrets.age")
	store := func(value string) ([]byte, os.FileInfo) {
		t.Helper()
		done(t, tv.vault.Set("wiki", "token", value, nil))
		data, err := os.ReadFile(file)
		done(t, err)
		info, err := os.Stat(file)
		done(t, err)
		return data, info
	}
	first, info := store("synthetic-1")
	_, second := store("synthetic-2")
	// The time an entry was changed is written with as many digits as it needs.
	for tries := 0; info.Size() != second.Size(); tries++ {
		if tries == 50 {
			t.Fatal("no two documents of the same size")
		}
		_, second = store("synthetic-2")
	}

	reads := countReads(t)
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	for range 3 {
		wantValue(t, client, tv.scope, "synthetic-2")
		done(t, client.Check(withTimeout(t), tv.scope))
		_, err := client.Names(withTimeout(t))
		done(t, err)
	}
	if n := reads.Load(); n != 1 {
		t.Fatalf("an unchanged vault was read %d times, want once", n)
	}

	done(t, os.WriteFile(file, first, 0o600))
	done(t, os.Chtimes(file, second.ModTime(), second.ModTime()))
	if now, err := os.Stat(file); err != nil || !os.SameFile(now, second) || now.Size() != second.Size() ||
		!now.ModTime().Equal(second.ModTime()) {
		t.Fatalf("the file replaced = %+v, %v, want nothing but its bytes changed", now, err)
	}
	wantValue(t, client, tv.scope, "synthetic-1")
	if n := reads.Load(); n != 2 {
		t.Fatalf("the vault was read %d times after one change, want twice", n)
	}
}

// A file of the vault that is damaged or was not written by it ends what the process held before: every
// request that needs it fails until the vault can be read again. The error carries no secret and no path.
func TestProcessRefusesATamperedVault(t *testing.T) {
	for file, want := range map[string]error{"secrets.age": ErrUnreadable, "approvals.age": vault.ErrApprovalsTampered,
		"recipient": ErrUnreadable, "pending/00.age": ErrUnreadable} {
		t.Run(file, func(t *testing.T) {
			tv := newTestVault(t)
			_, client := tv.serve(t, ServerOptions{Tokens: true})
			wantValue(t, client, tv.scope, testSecret)
			path := filepath.Join(tv.vault.Dir(), file)
			intact, err := os.ReadFile(path)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("synthetic-garbage"), 0o600); err != nil {
				t.Fatal(err)
			}

			for range 2 {
				wantRefused(t, client, tv.scope, want)
			}
			ctx := withTimeout(t)
			if err := client.Check(ctx, tv.scope); !errors.Is(err, want) || strings.Contains(err.Error(), tv.dir) {
				t.Errorf("Check() = %v, want %v without a path", err, want)
			}
			if err := client.Bind(ctx, tv.snap.Bindings); !errors.Is(err, want) {
				t.Errorf("Bind() = %v, want %v", err, want)
			}
			if _, err := client.Names(ctx); err == nil {
				t.Error("Names() succeeded")
			}
			wantRefused(t, client, tv.scope, want)

			if intact == nil {
				err = os.Remove(path)
			} else {
				err = os.WriteFile(path, intact, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			wantValue(t, client, tv.scope, testSecret)
		})
	}
}

// set, delete and bind change nothing the vault on disk does not hold: neither a secret nor an approval gets
// into the process through them, and none leaves it.
func TestProcessHoldsNothingAClientHandsIt(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	ctx := withTimeout(t)
	wider := tv.scope
	wider.Effects = []string{"read", "delete"}
	forged := vault.Bindings{IDs: tv.snap.Bindings.IDs,
		Approvals: map[string]string{"wiki": vault.Fingerprint(wider, tv.snap.Bindings.IDs["wiki"])}}
	if err := client.Bind(ctx, forged); err != nil {
		t.Fatalf("Bind() = %v", err)
	}
	wantRefused(t, client, wider, vault.ErrApprovalRequired)
	if err := client.Set(ctx, "wiki", "token", "synthetic-forged"); err != nil {
		t.Fatalf("Set() = %v", err)
	}
	wantValue(t, client, tv.scope, testSecret)
	if err := client.Delete(ctx, "wiki", "token"); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	wantValue(t, client, tv.scope, testSecret)
	if err := client.Bind(ctx, vault.Bindings{}); err != nil {
		t.Fatalf("Bind() = %v", err)
	}
	wantValue(t, client, tv.scope, testSecret)
}

// Two processes that rename credentials, each with its approval in a second file, never let the process see
// one file from before a rename and the other from after it.
func TestProcessNeverMixesStatesOfTwoWriters(t *testing.T) {
	tv := newTestVault(t)
	writers := []string{"alpha", "beta"}
	for _, name := range writers {
		done(t, tv.vault.Set(name, "token", "synthetic-"+name, nil))
		done(t, tv.vault.Approve([]vault.Scope{scopeOf(name, name)}))
	}
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	var helpers []*helperProcess
	for _, name := range writers {
		helpers = append(helpers, startHelper(t, helperSpec{Mode: "rename", ConfigPath: filepath.Join(tv.dir, "config.yaml"),
			Line: name}, "renaming"))
	}
	states := map[string]bool{}
	for slices.ContainsFunc(helpers, func(h *helperProcess) bool { return !h.ended(0) }) {
		states[wantOneState(t, client, writers)] = true
	}
	for i, h := range helpers {
		if last := h.line(t); last != "renamed" {
			t.Fatalf("the writer %s ended with %q", writers[i], last)
		}
		wantValue(t, client, scopeOf(writers[i], writers[i]), "synthetic-"+writers[i])
	}
	if len(states) < 2 {
		t.Fatalf("the process saw only %v while the writers ran", states)
	}
}

// wantOneState fails unless each approval the process tells is for an entry it tells in the same answer, and it
// hands out no other secret than the writer's own. It returns the names of the credentials it saw.
func wantOneState(t *testing.T, client *Client, writers []string) string {
	t.Helper()
	names, err := client.Names(withTimeout(t))
	done(t, err)
	seen := ""
	for _, name := range writers {
		credential := names.ApprovalCredentials[name]
		if _, ok := names.Entries[credential]; !ok {
			t.Fatalf("the approval of %s is for %q, but the entries are %v", name, credential, names.Entries)
		}
		seen += credential + " "
		// A rename since the names were told leaves nothing under the name asked for.
		value, found, err := client.Get(withTimeout(t), credential, "token", scopeOf(name, credential))
		if err != nil || found && value != "synthetic-"+name {
			t.Fatalf("Get() of %s = %q, %v, %v", credential, value, found, err)
		}
	}
	return seen
}
