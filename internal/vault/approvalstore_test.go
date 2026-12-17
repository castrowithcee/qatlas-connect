package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// openCompat returns the vault of release as a vault process holds it, unlocked with the key alone, so
// nothing was taken over yet.
func openCompat(t *testing.T, release string) (*Vault, compatMeta) {
	t.Helper()
	unlocked, meta := copyCompat(t, release, "encrypted", false)
	if _, err := unlocked.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	fresh, _ := copyCompat(t, release, "encrypted", false)
	v, err := OpenWithKey(fresh.Dir(), testKey(t, unlocked))
	if err != nil {
		t.Fatal(err)
	}
	return v, meta
}

func approvalsFileExists(t *testing.T, v *Vault) bool {
	t.Helper()
	exists, err := v.hasApprovalsFile()
	if err != nil {
		t.Fatal(err)
	}
	return exists
}

// The approvals of an earlier release hold in a vault process before anybody unlocked with the passphrase,
// and after the unlock that takes them over, in the vault process started with the key that unlock left.
func TestApprovalsHoldBeforeAndAfterTheTakeover(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := openCompat(t, release)
			holds := func(v *Vault, when string) {
				t.Helper()
				for _, scope := range meta.Scopes {
					if err := v.CheckApproval(scope); err != nil {
						t.Errorf("%s: CheckApproval(%s) = %v", when, scope.Connection, err)
					}
				}
			}
			holds(v, "before")
			if approvalsFileExists(t, v) {
				t.Error("reading took the approvals over")
			}
			before, err := v.Approvals()
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Approve(meta.Scopes); !errors.Is(err, kitapproval.ErrNotAdmin) {
				t.Errorf("Approve() without the passphrase = %v, want ErrNotAdmin", err)
			}
			if approvalsFileExists(t, v) {
				t.Error("a refused approval took the approvals over")
			}

			person := New(filepath.Dir(v.Dir()))
			if _, err := person.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			holds(person, "after")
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
			holds(restarted, "in the vault process after the takeover")
		})
	}
}

// An agent token approves in a vault nobody unlocked with the passphrase since the update: the other
// approvals are taken over with it, none is lost and none is added.
func TestTokenApprovesBeforeTheTakeover(t *testing.T) {
	for _, release := range documentApprovalReleases {
		t.Run(release, func(t *testing.T) {
			v, meta := openCompat(t, release)
			tokens, err := v.Tokens()
			if err != nil || len(tokens) != 1 {
				t.Fatal(tokens, err)
			}
			copied := meta.Scopes[0]
			copied.Connection = "copy"
			result, err := v.ApproveWithToken(tokens[0].Value, append(slices.Clone(meta.Scopes), copied), nil, time.Now())
			if err != nil || len(result.Changes) != 1 || !result.Changes[0].Approved {
				t.Fatalf("ApproveWithToken() = %+v, %v", result, err)
			}
			approvals, err := v.Approvals()
			if err != nil || len(approvals) != len(meta.Scopes)+1 {
				t.Fatalf("Approvals() = %v, %v", approvals, err)
			}
			for _, scope := range append(slices.Clone(meta.Scopes), copied) {
				if err := v.CheckApproval(scope); err != nil {
					t.Errorf("CheckApproval(%s) = %v", scope.Connection, err)
				}
			}
			if doc := heldDocument(t, v); len(doc.Approvals) != 0 {
				t.Error("secrets.age still holds approvals")
			}
		})
	}
}

// An approval forged in the document of an earlier release is not taken over, while the others are.
func TestTakeoverLeavesForgedApprovalsOut(t *testing.T) {
	v, meta := openCompat(t, "v3.3.0")
	doc := heldDocument(t, v)
	forged := doc.Approvals["conn-a"]
	forged.Scope.Targets = []string{"o/other"}
	doc.Approvals["conn-a"] = forged
	writeSecretsDoc(t, v, doc)
	person := New(filepath.Dir(v.Dir()))
	if _, err := person.Unlock(meta.Passphrase); err != nil {
		t.Fatal(err)
	}
	if err := person.CheckApproval(forged.Scope); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("CheckApproval() of the forged scope = %v, want ErrApprovalRequired", err)
	}
	approvals, err := person.Approvals()
	if _, held := approvals["conn-a"]; err != nil || held || len(approvals) != 1 {
		t.Errorf("Approvals() = %v, %v, want the valid one alone", approvals, err)
	}
}

// With no approval to take over, the forged ones are dropped all the same: revoking one counts, and it stays
// revoked.
func TestRevokeCountsAnApprovalNotTakenOver(t *testing.T) {
	v := approvedVault(t)
	approvals, err := v.Approvals()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.Dir(), approvalsFile)); err != nil {
		t.Fatal(err)
	}
	inconsistent := approvals["wiki"]
	inconsistent.Scope.Targets = nil
	doc := heldDocument(t, v)
	doc.Approvals = map[string]Approval{"wiki": inconsistent}
	writeSecretsDoc(t, v, doc)
	if removed, err := v.Revoke([]string{"wiki"}); err != nil || removed != 1 {
		t.Errorf("Revoke() = %d, %v, want 1", removed, err)
	}
	again := New(filepath.Dir(v.Dir()))
	if _, err := again.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	for _, vault := range []*Vault{v, again} {
		if err := vault.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalRequired) {
			t.Errorf("CheckApproval() after Revoke() = %v, want ErrApprovalRequired", err)
		}
	}
}

// An approvals.age an interrupted Decrypt left beside the plaintext document does not stand in the way of
// approving once the vault is encrypted anew.
func TestEncryptDropsALeftoverApprovalsFile(t *testing.T) {
	v := approvedVault(t)
	path := filepath.Join(v.Dir(), approvalsFile)
	left, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Decrypt("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, left, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := v.Encrypt("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	if err := v.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("CheckApproval() = %v, want ErrApprovalRequired", err)
	}
	if err := v.Approve([]Scope{wikiScope()}); err != nil {
		t.Errorf("Approve() = %v", err)
	}
}

func approvedVault(t *testing.T) *Vault {
	t.Helper()
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatal(err)
	}
	approveScopes(t, v, wikiScope())
	return v
}

// Once approvals.age exists, an approval in the document counts for nothing, so a revoked one stays revoked.
func TestDocumentApprovalsDoNotReviveARevokedOne(t *testing.T) {
	v := approvedVault(t)
	approvals, err := v.Approvals()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Revoke([]string{"wiki"}); err != nil {
		t.Fatal(err)
	}
	doc := heldDocument(t, v)
	doc.Approvals = approvals
	writeSecretsDoc(t, v, doc)
	if err := v.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("CheckApproval() = %v, want ErrApprovalRequired", err)
	}
	again := New(filepath.Dir(v.Dir()))
	if _, err := again.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	if err := again.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("CheckApproval() after an unlock = %v, want ErrApprovalRequired", err)
	}
	if len(heldDocument(t, again).Approvals) != 0 {
		t.Error("the unlock left the approvals in secrets.age")
	}
}

// Approvals are in approvals.age alone, never in the document or a plaintext file, and Decrypt removes them.
func TestApprovalsFileGoesWithTheEncryption(t *testing.T) {
	v := approvedVault(t)
	if !approvalsFileExists(t, v) {
		t.Fatal("approving wrote no approvals.age")
	}
	if doc := heldDocument(t, v); len(doc.Approvals) != 0 {
		t.Error("approving wrote into secrets.age")
	}
	if err := v.Decrypt("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	if approvalsFileExists(t, v) {
		t.Error("Decrypt() left approvals.age")
	}
	if plain, err := os.ReadFile(v.plainPath()); err != nil || strings.Contains(string(plain), "approvals") {
		t.Errorf("secrets.json holds approvals, err %v", err)
	}
	if err := v.Encrypt("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	if err := v.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("CheckApproval() after encrypting anew = %v, want ErrApprovalRequired", err)
	}
	if err := v.Approve([]Scope{wikiScope()}); err != nil {
		t.Errorf("Approve() after encrypting anew = %v", err)
	}
}

// An approvals.age that was altered, authenticated for another use, or merely encrypted to the public
// recipient is refused whole: nothing is released and nothing written over it.
func TestApprovalsFileRejectsForeignAndTampered(t *testing.T) {
	v := approvedVault(t)
	type file struct {
		Schema    int             `json:"schema"`
		Approvals json.RawMessage `json:"approvals"`
		MAC       string          `json:"mac"`
	}
	var base file
	if err := json.Unmarshal(readSealed(t, v, approvalsFile), &base); err != nil {
		t.Fatal(err)
	}
	macWith := func(label string) string {
		mac, err := kitvault.MAC(testKey(t, v), label, append([]byte("1\n"), base.Approvals...))
		if err != nil {
			t.Fatal(err)
		}
		return mac
	}
	if macWith(approvalsMACLabel) != base.MAC {
		t.Fatal("the check value is not the one under the approvals label")
	}
	for name, tamper := range map[string]func(f *file){
		"token label":    func(f *file) { f.MAC = macWith(tokenMACLabel) },
		"settings label": func(f *file) { f.MAC = macWith(settingsMACLabel) },
		"no check value": func(f *file) { f.MAC = "" },
		"altered": func(f *file) {
			f.Approvals = json.RawMessage(strings.Replace(string(f.Approvals), `"wiki"`, `"other"`, 1))
		},
	} {
		f := base
		tamper(&f)
		data, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		writeSealed(t, v, approvalsFile, data)
		if err := v.CheckApproval(wikiScope()); !errors.Is(err, ErrApprovalsTampered) {
			t.Errorf("%s: CheckApproval() = %v, want ErrApprovalsTampered", name, err)
		}
		if _, err := v.Bindings(); !errors.Is(err, ErrApprovalsTampered) {
			t.Errorf("%s: Bindings() = %v, want ErrApprovalsTampered", name, err)
		}
		if err := v.Approve([]Scope{wikiScope()}); !errors.Is(err, ErrApprovalsTampered) {
			t.Errorf("%s: Approve() = %v, want ErrApprovalsTampered", name, err)
		}
	}
}

// Undoing a revocation puts back what it removed, and leaves what another process approved or revoked since.
func TestRevokeUndoLeavesForeignApprovals(t *testing.T) {
	v := approvedVault(t)
	second, third := wikiScope(), wikiScope()
	second.Connection, third.Connection = "second", "third"
	approveScopes(t, v, second, third)
	removed, undo, err := v.RevokeUndoable([]string{"wiki", "second"})
	if err != nil || removed != 2 {
		t.Fatalf("RevokeUndoable() = %d, %v", removed, err)
	}
	other := New(filepath.Dir(v.Dir()))
	if _, err := other.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	narrowed, foreign := second, wikiScope()
	narrowed.Effects, foreign.Connection = []string{"read"}, "foreign"
	approveScopes(t, other, narrowed, foreign)
	if _, err := other.Revoke([]string{"third"}); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Fatalf("undo() = %v", err)
	}
	for _, scope := range []Scope{wikiScope(), narrowed, foreign} {
		if err := v.CheckApproval(scope); err != nil {
			t.Errorf("CheckApproval(%s) = %v", scope.Connection, err)
		}
	}
	for _, scope := range []Scope{second, third} {
		if err := v.CheckApproval(scope); !errors.Is(err, ErrApprovalRequired) {
			t.Errorf("CheckApproval(%s) = %v, want ErrApprovalRequired", scope.Connection, err)
		}
	}
}

// renamedReader is s after wiki-reader was renamed to a-reader.
func renamedReader(s Scope) Scope {
	if s.Credential == "wiki-reader" {
		s.Credential = "a-reader"
	}
	s.Forward = slices.Clone(s.Forward)
	for i := range s.Forward {
		if s.Forward[i].Name == "wiki-reader" {
			s.Forward[i].Name = "a-reader"
		}
	}
	return s
}

func wantApproved(t *testing.T, v *Vault, when string, scopes ...Scope) {
	t.Helper()
	for _, scope := range scopes {
		if err := v.CheckApproval(scope); err != nil {
			t.Errorf("CheckApproval(%s) %s = %v", scope.Connection, when, err)
		}
	}
}

// A credential rename carries the approvals of connections that read it, that release it, and that do both;
// a scope that changes more than the name is refused, and then the entry keeps its old name too.
func TestRenameCarriesReadersAndReleases(t *testing.T) {
	v := approvedVault(t)
	if err := v.Set("other-reader", "token", "synthetic-other", nil); err != nil {
		t.Fatal(err)
	}
	fields := func(name string) ForwardSecret { return ForwardSecret{Name: name, Fields: []string{"token"}} }
	releases, both := wikiScope(), wikiScope()
	releases.Connection, releases.Credential = "releases", "other-reader"
	releases.Forward = []ForwardSecret{fields("other-reader"), fields("wiki-reader")}
	both.Connection, both.Forward = "both", []ForwardSecret{fields("wiki-reader")}
	approveScopes(t, v, releases, both)

	scopes := []Scope{wikiScope(), releases, both}
	rename := CredentialRename{From: "wiki-reader", To: "a-reader", Entry: true}
	for _, scope := range scopes {
		rename.Carry = append(rename.Carry, ScopeRename{Before: scope, After: renamedReader(scope), ConnectionID: "id-" + scope.Connection})
	}

	widening := rename
	widening.Carry = slices.Clone(rename.Carry)
	widening.Carry[2].After.Effects = []string{"read", "create", "delete"}
	if _, _, err := v.RenameCredential(widening); !errors.Is(err, kitapproval.ErrChanged) {
		t.Fatalf("RenameCredential() that widens = %v, want ErrChanged", err)
	}
	if held, _ := v.HasEntry("wiki-reader"); !held {
		t.Error("the refused rename renamed the entry")
	}
	wantApproved(t, v, "after the refused rename", scopes...)

	carried, undo, err := v.RenameCredential(rename)
	if err != nil || !slices.Equal(carried, []string{"both", "releases", "wiki"}) {
		t.Fatalf("RenameCredential() = %v, %v", carried, err)
	}
	for _, c := range rename.Carry {
		wantApproved(t, v, "after the rename", c.After)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	wantApproved(t, v, "after the undo", scopes...)
}
