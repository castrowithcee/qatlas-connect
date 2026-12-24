package vault

import (
	"encoding/json"
	"errors"
	"path/filepath"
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

// rawDocument returns the members of the document of the vault unlocked in v, unknown ones included.
func rawDocument(t *testing.T, v *Vault) map[string]json.RawMessage {
	t.Helper()
	snap, err := v.kv.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(snap.Document, &members); err != nil {
		t.Fatal(err)
	}
	return members
}

// plantApprovals writes approvals of scopes into the document of the vault unlocked in v, in the form earlier
// releases kept them there, each with the fingerprint that matches it.
func plantApprovals(t *testing.T, v *Vault, scopes ...Scope) {
	t.Helper()
	approvals := map[string]Approval{}
	for _, s := range scopes {
		id := heldDocument(t, v).ids()[s.Credential]
		approvals[s.Connection] = Approval{Fingerprint: Fingerprint(s, id), Scope: s, CredentialID: id,
			Approved: time.Now().UTC()}
	}
	members := rawDocument(t, v)
	var err error
	if members["approvals"], err = json.Marshal(approvals); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(members)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.kv.Write(data); err != nil {
		t.Fatal(err)
	}
}

// The approvals an earlier release kept in its document hold nowhere: not in a vault process before the move
// to a hybrid key and not after the unlock that moves the vault, which says that they are missing. An agent
// token, whose models lost their approval too, approves nothing. A person approves the connections once, and
// the next write leaves the old approvals out of the document.
func TestDocumentApprovalsAreNotTakenOver(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			process, meta := openCompat(t, release)
			wantRefused(t, process, "in a vault process before the move", meta.Scopes...)
			if err := process.Approve(meta.Scopes); !errors.Is(err, kitapproval.ErrNotAdmin) {
				t.Errorf("Approve() without the passphrase = %v, want ErrNotAdmin", err)
			}

			person, meta := copyCompat(t, release, "encrypted", false)
			if _, err := person.Unlock(meta.Passphrase); err != nil || !moved(t, person) {
				t.Fatalf("Unlock() = %v, want the vault moved", err)
			}
			if rawDocument(t, person)["approvals"] == nil {
				t.Fatal("the fixture holds no approvals in its document")
			}
			wantRefused(t, person, "after the move", meta.Scopes...)
			wantMissing(t, person, true)
			if approvals, err := person.Approvals(); err != nil || len(approvals) != 0 || approvalsFileExists(t, person) {
				t.Errorf("Approvals() = %v, %v, want none", approvals, err)
			}
			tokens, err := person.Tokens()
			if err != nil || len(tokens) != 1 {
				t.Fatalf("Tokens() = %d, %v", len(tokens), err)
			}
			result, err := person.ApproveWithToken(tokens[0].Value, meta.Scopes, nil, time.Now())
			if err != nil || len(result.Changes) != len(meta.Scopes) {
				t.Fatalf("ApproveWithToken() = %+v, %v, want every connection open", result, err)
			}
			wantRefused(t, person, "after the token", meta.Scopes...)

			approveScopes(t, person, meta.Scopes...)
			if err := person.Set("other", "token", "x", nil); err != nil {
				t.Fatal(err)
			}
			if rawDocument(t, person)["approvals"] != nil {
				t.Error("a write kept the approvals in the document")
			}
			next := unlocked(t, person, meta.Passphrase)
			wantApproved(t, next, "after approving again", meta.Scopes...)
			wantMissing(t, next, false)
		})
	}
}

// Approvals planted in the document count for nothing, so a revoked one stays revoked and an invented one is
// refused, in this process and after the next unlock.
func TestPlantedDocumentApprovalsHoldNothing(t *testing.T) {
	v := approvedVault(t)
	if removed, err := v.Revoke([]string{"wiki"}); err != nil || removed != 1 {
		t.Fatalf("Revoke() = %d, %v", removed, err)
	}
	invented := wikiScope()
	invented.Connection = "invented"
	plantApprovals(t, v, wikiScope(), invented)
	wantRefused(t, v, "with planted approvals", wikiScope(), invented)
	wantRefused(t, unlocked(t, v, "s3cret-phrase"), "after an unlock", wikiScope(), invented)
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
