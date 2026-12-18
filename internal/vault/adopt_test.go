package vault

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
)

func wantRefused(t *testing.T, v *Vault, when string, scopes ...Scope) {
	t.Helper()
	for _, scope := range scopes {
		if err := v.CheckApproval(scope); !errors.Is(err, ErrApprovalRequired) {
			t.Errorf("CheckApproval(%s) %s = %v, want ErrApprovalRequired", scope.Connection, when, err)
		}
	}
}

// block puts a directory in place of the file name of v, so that writing it fails, and returns its removal.
func block(t *testing.T, v *Vault, name string) func() {
	t.Helper()
	path := filepath.Join(v.Dir(), name)
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
}

func unlocked(t *testing.T, v *Vault, passphrase string) *Vault {
	t.Helper()
	next := New(filepath.Dir(v.Dir()))
	if _, err := next.Unlock(passphrase); err != nil {
		t.Fatal(err)
	}
	return next
}

func wantMissing(t *testing.T, v *Vault, want bool) {
	t.Helper()
	if st, err := v.Status(); err != nil || st.ApprovalsMissing != want {
		t.Errorf("Status().ApprovalsMissing = %v, %v, want %v", st.ApprovalsMissing, err, want)
	}
}

// The approvals of an earlier release hold nowhere before the unlock that moves the vault from its X25519
// key; that unlock takes them over with their times and ids, and from then on they hold everywhere.
func TestApprovalsAreTakenOverByTheMove(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := openCompat(t, release)
			wantRefused(t, v, "in a vault process before the move", meta.Scopes...)
			if err := v.Approve(meta.Scopes); !errors.Is(err, kitapproval.ErrNotAdmin) {
				t.Errorf("Approve() without the passphrase = %v, want ErrNotAdmin", err)
			}
			before := heldDocument(t, v).Approvals
			if approvalsFileExists(t, v) || len(before) != len(meta.Scopes) {
				t.Fatalf("the vault process changed the approvals of the document: %d left", len(before))
			}

			person := unlocked(t, v, meta.Passphrase)
			if !moved(t, person) {
				t.Fatal("the unlock did not move the vault")
			}
			wantApproved(t, person, "after the move", meta.Scopes...)
			after, err := person.Approvals()
			if err != nil || len(after) != len(before) {
				t.Fatalf("Approvals() = %v, %v", after, err)
			}
			for name, a := range after {
				if !a.Approved.Equal(before[name].Approved) || a.ConnectionID != before[name].ConnectionID {
					t.Errorf("%s = %+v, want the time and the id kept", name, a)
				}
			}
			restarted, err := OpenWithKey(v.Dir(), testKey(t, person))
			if err != nil {
				t.Fatal(err)
			}
			wantApproved(t, restarted, "in the vault process after the move", meta.Scopes...)
			later := unlocked(t, v, meta.Passphrase)
			wantApproved(t, later, "after the next unlock", meta.Scopes...)
			wantMissing(t, later, false)
		})
	}
}

// forgeApprovals writes into the document of the vault unlocked in v approvals for widened, invented and
// unchanged scopes, each with the fingerprint that matches it, and returns those scopes.
func forgeApprovals(t *testing.T, v *Vault, meta compatMeta) []Scope {
	t.Helper()
	widened, invented := meta.Scopes[0], meta.Scopes[0]
	widened.Targets = []string{"o/a", "o/z"}
	invented.Connection = "invented"
	scopes := []Scope{widened, invented, meta.Scopes[1]}
	doc := heldDocument(t, v)
	doc.Approvals = map[string]Approval{}
	for _, s := range scopes {
		id := doc.ids()[s.Credential]
		doc.Approvals[s.Connection] = Approval{Fingerprint: Fingerprint(s, id), Scope: s, CredentialID: id,
			Approved: time.Now().UTC()}
	}
	writeSecretsDoc(t, v, doc)
	return scopes
}

// Once the vault moved, approvals in the document are never taken over, whatever file without a secret is
// gone, and none holds, not after the real document is back either; a vault that no longer opens approves
// nothing at all. An agent token takes nothing over.
func TestMovedVaultTakesNoApprovalsFromTheDocument(t *testing.T) {
	for _, release := range documentApprovalReleases {
		for _, gone := range []string{"", settingsFile, recipientFile, bridgeFile, previousFile} {
			t.Run(release+" "+gone, func(t *testing.T) { wantNoTakeoverAfterTheMove(t, release, gone) })
		}
	}
}

// wantNoTakeoverAfterTheMove is TestMovedVaultTakesNoApprovalsFromTheDocument for the vault of release with
// the file gone removed, or none for "".
func wantNoTakeoverAfterTheMove(t *testing.T, release, gone string) {
	v, meta := copyCompat(t, release, "encrypted", false)
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	key := testKey(t, v)
	real, err := os.ReadFile(v.secretsPath())
	if err != nil {
		t.Fatal(err)
	}
	all := append(forgeApprovals(t, v, meta), meta.Scopes...)
	for _, name := range []string{approvalsFile, gone} {
		if err := os.Remove(filepath.Join(v.Dir(), name)); name != "" && err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	person := New(filepath.Dir(v.Dir()))
	if _, err := person.Unlock(meta.Passphrase); err == nil {
		wantRefused(t, person, "after the unlock", all...)
	} else if gone == "" {
		t.Fatal(err)
	}
	if approvalsFileExists(t, v) {
		t.Fatal("the unlock took the approvals of the document over")
	}
	if process, err := OpenWithKey(v.Dir(), key); err == nil {
		wantTokenApprovesNothing(t, process, all)
	}
	if gone != "" {
		return
	}
	if err := os.WriteFile(v.secretsPath(), real, 0o600); err != nil {
		t.Fatal(err)
	}
	again := unlocked(t, v, meta.Passphrase)
	wantRefused(t, again, "with the real document back", all...)
	wantMissing(t, again, true)
}

// wantTokenApprovesNothing fails unless the agent token of the fixture, in the vault process v, approves
// none of current and leaves no approvals.age.
func wantTokenApprovesNothing(t *testing.T, v *Vault, current []Scope) {
	t.Helper()
	tokens, err := v.Tokens()
	if err != nil || len(tokens) == 0 {
		t.Fatalf("Tokens() = %d, %v", len(tokens), err)
	}
	result, err := v.ApproveWithToken(tokens[0].Value, current, nil, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range result.Changes {
		if change.Approved {
			t.Errorf("the token approved %s", change.Connection)
		}
	}
	if approvalsFileExists(t, v) {
		t.Error("the token wrote approvals.age")
	}
	wantRefused(t, v, "after the token", current...)
}

// An agent token takes nothing over before the move and leaves the approvals of the document for it; after
// the move it approves what it covers and nothing else.
func TestTokenTakesNothingOver(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := openCompat(t, release)
			copied := meta.Scopes[0]
			copied.Connection = "copy"
			current := append(slices.Clone(meta.Scopes), copied)
			wantTokenApprovesNothing(t, v, current)
			if len(heldDocument(t, v).Approvals) != len(meta.Scopes) {
				t.Fatal("the token removed the approvals of the document")
			}

			person := unlocked(t, v, meta.Passphrase)
			wantApproved(t, person, "after the move", meta.Scopes...)
			wantRefused(t, person, "after the move", copied)
			process, err := OpenWithKey(v.Dir(), testKey(t, person))
			if err != nil {
				t.Fatal(err)
			}
			tokens, err := process.Tokens()
			if err != nil || len(tokens) != 1 {
				t.Fatal(tokens, err)
			}
			result, err := process.ApproveWithToken(tokens[0].Value, current, nil, time.Now())
			if err != nil || len(result.Changes) != 1 || result.Changes[0].Connection != "copy" || !result.Changes[0].Approved {
				t.Fatalf("ApproveWithToken() after the move = %+v, %v", result, err)
			}
			wantApproved(t, process, "after the token", current...)
		})
	}
}

// A move that ends early, and a takeover that cannot be written with it, leave the approvals holding in the
// process of that unlock, and the next unlock, which completes the move, takes them over.
func TestInterruptedMoveTakesTheApprovalsOverLater(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := copyCompat(t, release, "encrypted", false)
			unblockMove, unblockTakeover := block(t, v, previousFile), block(t, v, approvalsChangeLockFile)
			if _, err := v.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			if moved(t, v) || approvalsFileExists(t, v) {
				t.Fatal("the vault moved, or the approvals were taken over")
			}
			wantApproved(t, v, "in the process of the interrupted move", meta.Scopes...)
			wantMissing(t, v, false)
			unblockMove()
			unblockTakeover()
			next := unlocked(t, v, meta.Passphrase)
			if !moved(t, next) || !approvalsFileExists(t, next) {
				t.Fatal("the next unlock did not complete the move and the takeover")
			}
			wantApproved(t, next, "after the completed move", meta.Scopes...)
		})
	}
}

// A takeover that fails once the vault moved loses the approvals rather than trusting the document later:
// they hold only in the process of the move, the vault reports them missing, and approving again restores
// them. A revocation stays in force all along.
func TestTakeoverFailedAfterTheMove(t *testing.T) {
	v, meta := copyCompat(t, "v3.10.0", "encrypted", false)
	unblock := block(t, v, approvalsChangeLockFile)
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	if !moved(t, v) || approvalsFileExists(t, v) {
		t.Fatal("want the vault moved without approvals.age")
	}
	wantApproved(t, v, "in the process of the move", meta.Scopes...)
	wantMissing(t, v, false)
	unblock()

	next := unlocked(t, v, meta.Passphrase)
	wantRefused(t, next, "after the next unlock", meta.Scopes...)
	wantMissing(t, next, true)
	wantMissing(t, New(filepath.Dir(v.Dir())), true)
	if removed, err := next.Revoke([]string{meta.Scopes[0].Connection}); err != nil || removed != 1 {
		t.Errorf("Revoke() = %d, %v, want the approval left in the document removed", removed, err)
	}
	approveScopes(t, next, meta.Scopes...)
	wantApproved(t, next, "after approving again", meta.Scopes...)
	wantMissing(t, next, false)
}

// A revocation in the process of the move holds after it, also when the move ended early and the next unlock
// completes it.
func TestRevokeHoldsAcrossTheMove(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		v, meta := copyCompat(t, "v3.3.0", "encrypted", false)
		unblock := func() {}
		if interrupted {
			unblock = block(t, v, previousFile)
		}
		if _, err := v.Unlock(meta.Passphrase); err != nil {
			t.Fatal(err)
		}
		if removed, err := v.Revoke([]string{meta.Scopes[0].Connection}); err != nil || removed != 1 {
			t.Fatalf("Revoke() = %d, %v", removed, err)
		}
		unblock()
		next := unlocked(t, v, meta.Passphrase)
		wantRefused(t, next, "after the move", meta.Scopes[0])
		wantApproved(t, next, "after the move", meta.Scopes[1])
	}
}

// fresh is a connection no fixture approved, which a test approves to change the approvals.
func fresh(meta compatMeta) Scope {
	scope := meta.Scopes[0]
	scope.Connection = "fresh"
	return scope
}

// wantOnlyApproved fails unless the approvals v holds are exactly those of names.
func wantOnlyApproved(t *testing.T, v *Vault, names ...string) {
	t.Helper()
	approvals, err := v.Approvals()
	got := slices.Sorted(maps.Keys(approvals))
	if err != nil || !slices.Equal(got, slices.Sorted(slices.Values(names))) {
		t.Errorf("Approvals() = %v, %v, want %v", got, err, names)
	}
}

// In the process of the move, approvals the document gains on disk afterwards hold nothing and are never
// taken over, whether that process took the approvals over or could not.
func TestMovingProcessTakesNoLaterDocumentApprovals(t *testing.T) {
	for _, takeover := range []bool{true, false} {
		v, meta := copyCompat(t, "v3.3.0", "encrypted", false)
		unblock := func() {}
		if !takeover {
			unblock = block(t, v, approvalsChangeLockFile)
		}
		if _, err := v.Unlock(meta.Passphrase); err != nil {
			t.Fatal(err)
		}
		unblock()
		all := append(forgeApprovals(t, v, meta), meta.Scopes...)
		if err := os.Remove(filepath.Join(v.Dir(), approvalsFile)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		wantRefused(t, v, "in the process of the move", all...)
		approveScopes(t, v, fresh(meta))
		wantOnlyApproved(t, v, "fresh")
		wantRefused(t, v, "after a change of the approvals", all...)
		wantOnlyApproved(t, unlocked(t, v, meta.Passphrase), "fresh")
	}
}

// A revocation from another process while the process of the move could not take the approvals over holds in
// that process too once it reads the document again, and its takeover leaves the revoked one out.
func TestRevokeFromAnotherProcessHoldsInTheMovingOne(t *testing.T) {
	v, meta := copyCompat(t, "v3.10.0", "encrypted", false)
	unblock := block(t, v, approvalsChangeLockFile)
	if _, err := v.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	unblock()
	wantApproved(t, v, "in the process of the move", meta.Scopes...)
	revoked, kept := meta.Scopes[0], meta.Scopes[1]

	second := unlocked(t, v, meta.Passphrase)
	if removed, err := second.Revoke([]string{revoked.Connection}); err != nil || removed != 1 {
		t.Fatalf("Revoke() from another process = %d, %v", removed, err)
	}
	if err := v.refresh(); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, v, "after the revocation", revoked)
	wantApproved(t, v, "after the revocation", kept)
	approveScopes(t, v, fresh(meta))
	wantOnlyApproved(t, v, kept.Connection, "fresh")
	later := unlocked(t, v, meta.Passphrase)
	wantRefused(t, later, "after the takeover", revoked)
	wantApproved(t, later, "after the takeover", kept, fresh(meta))
}

// A vault created with a hybrid key has no approvals.age until its first approval, which is not reported as
// missing; neither is a vault that has not moved yet.
func TestApprovalsMissingOnlyAfterTheMove(t *testing.T) {
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	wantMissing(t, v, false)
	wantMissing(t, New(filepath.Dir(v.Dir())), false)
	stale, _ := copyCompat(t, "v3.10.0", "encrypted", false)
	wantMissing(t, stale, false)
}
