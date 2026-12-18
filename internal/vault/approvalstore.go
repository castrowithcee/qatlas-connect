package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	"github.com/castrowithcee/qatlas-kit/filelock"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// approvalsFile holds the approvals, by connection name. It exists only while the vault is encrypted and once
// a connection was approved; where it exists, it alone says what is approved.
const approvalsFile = "approvals.age"

// approvalsMACLabel is the HKDF context the key that authenticates approvals.age is derived with. It differs
// from those of tokens.age, settings.age and the log, so none of these keys can stand in for another.
const approvalsMACLabel = "qatlas-connect connection approvals v1"

// Lock files of the approvals. approvalsLockFile is the kit's, held by each single write;
// approvalsChangeLockFile is held around everything one change here reads, decides and writes. The leading
// dot keeps them out of a backup of the vault's files.
const (
	approvalsLockFile       = ".approvals.lock"
	approvalsChangeLockFile = ".approvals-change.lock"
)

var (
	// ErrApprovalTaken reports a rename onto a name the vault already holds an approval for that belongs to
	// another connection.
	ErrApprovalTaken = errors.New("the vault holds an approval of another connection under the new name")
	// ErrApprovalsTampered reports an approvals.age the vault did not write itself or that is damaged. No
	// approval of it is used.
	ErrApprovalsTampered = errors.New("approvals.age was not written by this vault or is damaged; no approval of " +
		"it is used, so no connection reads a vault credential: remove the file and approve the connections again")
)

// storeOf returns the store of the approvals of kv.
func storeOf(kv *kitvault.Vault) *kitapproval.Store {
	store, err := kitapproval.New(kitapproval.Options{
		Vault: kv, File: approvalsFile, LockName: approvalsLockFile, MACLabel: approvalsMACLabel,
		FingerprintLabel: fingerprintLabel, PreviousFingerprintLabels: []string{legacyFingerprintLabel},
		UndoOnlyOwnChange: true,
	})
	if err != nil {
		// The options are fixed; only a programming error makes them invalid.
		panic(err)
	}
	return store
}

// mapApprovalsErr gives an error of the kit's store the form this package reports.
func mapApprovalsErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, kitvault.ErrMACMismatch), errors.Is(err, kitvault.ErrDamaged):
		return ErrApprovalsTampered
	case errors.Is(err, kitvault.ErrLocked):
		return ErrNotUnlocked
	case errors.Is(err, kitvault.ErrAbsent):
		return ErrNotEncrypted
	}
	return err
}

// proofOf proves that passphrase opens kv, unlocking it when it is locked, and returns the proof the kit asks
// for before it approves. The passphrase comes from the person at the terminal, in the terminal interface or
// in the coupled browser; no surface takes one from anywhere else.
func proofOf(kv *kitvault.Vault, passphrase string) (kitapproval.Admin, error) {
	return kitapproval.Authorize(kv, kitapproval.AuthorizeOptions{
		Prompt:        unlockPrompt,
		PersonChannel: func(string) (string, error) { return passphrase, nil },
	})
}

// authorize keeps the proof for the vault just encrypted with passphrase. Should it fail, the vault is
// encrypted all the same and approving asks for the next unlock.
func (v *Vault) authorize(passphrase string) {
	admin, _ := proofOf(v.kv, passphrase)
	v.setAdmin(admin)
}

func (v *Vault) setAdmin(admin kitapproval.Admin) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.admin = admin
}

func (v *Vault) adminProof() kitapproval.Admin {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.admin
}

// hasApprovalsFile reports whether approvals.age exists.
func (v *Vault) hasApprovalsFile() (bool, error) {
	_, err := os.Stat(filepath.Join(v.dir, approvalsFile))
	if isNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// approvalsWith returns the approvals of the vault unlocked in this process, whose document is doc: those of
// approvals.age, or, until it exists, those an earlier release left in the document, but only where this
// process may take them over (see adoptable). Otherwise no connection is approved.
func (v *Vault) approvalsWith(doc *document) (map[string]Approval, error) {
	out := map[string]Approval{}
	exists, err := v.hasApprovalsFile()
	if err != nil {
		return nil, err
	}
	if !exists {
		if !v.adoptable() {
			return out, nil
		}
		for name, approval := range doc.Approvals {
			out[name] = approval
		}
		return out, nil
	}
	stored, err := v.store.Approvals()
	if err != nil {
		return nil, mapApprovalsErr(err)
	}
	for name, approval := range stored {
		var state approvalState
		if err := json.Unmarshal(approval.State, &state); err != nil {
			return nil, ErrApprovalsTampered
		}
		out[name] = Approval{Fingerprint: approval.Fingerprint, Scope: state.scope(name),
			CredentialID: state.CredentialID, Approved: approval.Approved, ConnectionID: approval.Tag}
	}
	return out, nil
}

// unlockedApprovals returns the document and the approvals of the vault unlocked in this process.
func (v *Vault) unlockedApprovals() (*document, map[string]Approval, error) {
	doc, err := v.unlockedDocument()
	if err != nil {
		return nil, nil, err
	}
	approvals, err := v.approvalsWith(doc)
	return doc, approvals, err
}

// changeApprovals runs change with the document as it is on disk now and the approvals, which no other change
// alters until it returns. It fails before that when another process switched the vault, so nothing is written
// for a key that is gone. change calls adoptApprovals before its first write of an approval.
func (v *Vault) changeApprovals(change func(doc *document, approvals map[string]Approval) error) error {
	if _, err := v.unlockedDocument(); err != nil {
		return err
	}
	unlock, err := v.lockApprovals()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.refresh(); err != nil {
		return err
	}
	doc, approvals, err := v.unlockedApprovals()
	if err != nil {
		return err
	}
	return change(doc, approvals)
}

// refresh makes this process hold the document as it is on disk now, which an update that changes nothing does
// too. It fails when another process switched the vault.
func (v *Vault) refresh() error {
	_, _, err := v.updatePending(func(*document, []kitvault.Pending) (bool, []string, error) {
		return false, nil, nil
	})
	return err
}

func (v *Vault) lockApprovals() (unlock func(), err error) {
	path := filepath.Join(v.dir, approvalsChangeLockFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the lock %s: %w", path, err)
	}
	if err := filelock.Lock(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	return func() {
		_ = filelock.Unlock(f)
		_ = f.Close()
	}, nil
}

// adoptable reports whether this process may take over the approvals an earlier release left in secrets.age:
// only while the passphrase unlocked the vault here with a key file that held the X25519 key until then, so
// this unlock moved it to a hybrid key, or would have but could not. That rests on what the passphrase
// decrypted alone, never on a file anyone who can write the directory can replace.
func (v *Vault) adoptable() bool { return v.kv.UnlockedFromX25519() }

// adoptApprovals takes the approvals an earlier release left in secrets.age over into approvals.age, with
// their times and config ids, and then removes them from secrets.age; it does nothing once that is done. An
// approval whose fingerprint is not the one of its own recorded scope never held and is left out. Until
// approvals.age exists, only a process for which adoptable holds takes them over, and every other one leaves
// them where they are; once it exists, the document's approvals count for nothing and are removed, so a
// removal that fails revives none. The takeover rests on the proof a person gave this process. It runs within
// changeApprovals.
func (v *Vault) adoptApprovals() error {
	doc, err := v.unlockedDocument()
	if err != nil || len(doc.Approvals) == 0 {
		return err
	}
	exists, err := v.hasApprovalsFile()
	if err != nil {
		return err
	}
	if !exists {
		if !v.adoptable() {
			return nil
		}
		given := make(map[string]kitapproval.Approval, len(doc.Approvals))
		for name, approval := range doc.Approvals {
			if name == "" || approval.Approved.IsZero() ||
				!FingerprintMatches(approval.Fingerprint, approval.Scope, approval.CredentialID) {
				continue
			}
			state, err := json.Marshal(stateOf(approval.Scope, approval.CredentialID))
			if err != nil {
				return err
			}
			given[name] = kitapproval.Approval{Fingerprint: approval.Fingerprint, State: state,
				Approved: approval.Approved, Tag: approval.ConnectionID}
		}
		// With nothing to take over, the document is cleared all the same, so a revocation counts.
		if len(given) > 0 {
			if err := v.store.Adopt(v.adminProof(), given); err != nil {
				return mapApprovalsErr(err)
			}
		}
	}
	_, _, err = v.updatePending(func(doc *document, _ []kitvault.Pending) (bool, []string, error) {
		held := len(doc.Approvals) > 0
		doc.Approvals = nil
		return held, nil, nil
	}, kitvault.ExemptFromCheckpoints())
	return err
}

// delegatedBy is the proof of token, which a person created, for the states covers accepts.
func (v *Vault) delegatedBy(token Token, covers func(name string, state json.RawMessage) bool) kitapproval.DelegatedProof {
	proof := kitapproval.DelegatedProof{Vault: v.kv, Unlimited: token.Expires == nil,
		Covers: func(name string, state json.RawMessage) (bool, error) { return covers(name, state), nil }}
	if token.Expires != nil {
		proof.Expires = *token.Expires
	}
	return proof
}

// itemOf is the approval of scope for the credential entry id, recording the config id connectionID.
func itemOf(scope Scope, id, connectionID string) kitapproval.Item {
	return kitapproval.Item{Name: scope.Connection, State: stateOf(scope, id), Shown: Fingerprint(scope, id),
		Tag: connectionID}
}

// Approve records scopes as approved, each for the credential entry its credential names now. It needs the
// vault unlocked with its passphrase in this process. A scope whose credential the vault holds no entry for is
// refused, and nothing is approved then: there is no secret to approve access to yet.
func (v *Vault) Approve(scopes []Scope) error {
	return v.ApproveConnections(scopes, nil)
}

// ApproveConnections is Approve that also records the config id of each connection, from ids by connection
// name; a connection without an entry, or with an empty id, is approved without one.
func (v *Vault) ApproveConnections(scopes []Scope, ids map[string]string) error {
	if _, err := v.unlockedDocument(); err != nil {
		return err
	}
	if len(scopes) == 0 {
		return nil
	}
	return v.changeApprovals(func(*document, map[string]Approval) error {
		var items []kitapproval.Item
		// The entries are those on disk with every pending write merged, which this writes when there is one.
		_, _, err := v.update(func(doc *document) (bool, error) {
			items = nil
			approved := map[string]kitapproval.Item{}
			for _, scope := range scopes {
				entry, ok := doc.byName(scope.Credential)
				if !ok || entry.ID == "" {
					return false, fmt.Errorf("connection %s cannot be approved: the vault holds no secret of credential %s",
						scope.Connection, scope.Credential)
				}
				approved[scope.Connection] = itemOf(scope, entry.ID, ids[scope.Connection])
			}
			for _, item := range approved {
				items = append(items, item)
			}
			return true, nil
		})
		if err != nil {
			return err
		}
		if err := v.adoptApprovals(); err != nil {
			return err
		}
		return mapApprovalsErr(v.store.Approve(v.adminProof(), items...))
	})
}

// writeCovered approves covered and removes the approvals of deleted on the proof of token: all of it or
// nothing.
func (v *Vault) writeCovered(token Token, covered []kitapproval.Item, deleted []string) error {
	if err := v.adoptApprovals(); err != nil {
		return err
	}
	_, undo, err := v.store.Revoke(deleted...)
	if err != nil || len(covered) == 0 {
		return mapApprovalsErr(err)
	}
	proof := v.delegatedBy(token, func(name string, state json.RawMessage) bool {
		return slices.ContainsFunc(covered, func(item kitapproval.Item) bool {
			data, err := json.Marshal(item.State)
			return err == nil && item.Name == name && string(data) == string(state)
		})
	})
	if err := v.store.ApproveDelegated(proof, covered...); err != nil {
		if undo != nil {
			if undoErr := undo(); undoErr != nil {
				err = fmt.Errorf("%w; the approvals removed could not be put back: %v", err, undoErr)
			}
		}
		if errors.Is(err, kitapproval.ErrDelegationExpired) {
			return ErrTokenExpired
		}
		return mapApprovalsErr(err)
	}
	return nil
}

// Revoke removes the approvals of the named connections, for a connection that was deleted or renamed. It
// reports how many it removed and needs the vault unlocked in this process.
func (v *Vault) Revoke(connections []string) (int, error) {
	removed, _, err := v.RevokeUndoable(connections)
	return removed, err
}

// RevokeUndoable is Revoke that also returns undo, which puts back the approvals this call removed wherever
// nobody approved the connection anew since, and leaves every other one alone. undo is nil when err is not.
func (v *Vault) RevokeUndoable(connections []string) (removed int, undo func() error, err error) {
	undo = func() error { return nil }
	err = v.changeApprovals(func(_ *document, approvals map[string]Approval) error {
		held := map[string]bool{}
		for _, name := range connections {
			if _, ok := approvals[name]; ok {
				held[name] = true
			}
		}
		if len(held) == 0 {
			return nil
		}
		if err := v.adoptApprovals(); err != nil {
			return err
		}
		_, kitUndo, err := v.store.Revoke(connections...)
		if err != nil {
			return mapApprovalsErr(err)
		}
		// An approval the takeover left out is gone as well and counts.
		removed = len(held)
		if kitUndo != nil {
			undo = v.undoOf(kitUndo)
		}
		return nil
	})
	if err != nil {
		return 0, nil, err
	}
	return removed, undo, nil
}

// undoOf runs the kit's undos, the last change first, while no other change of the approvals runs.
func (v *Vault) undoOf(undos ...kitapproval.Undo) func() error {
	return func() error {
		unlock, err := v.lockApprovals()
		if err != nil {
			return err
		}
		defer unlock()
		if err := v.refresh(); err != nil {
			return err
		}
		return runUndos(undos)
	}
}

func runUndos(undos []kitapproval.Undo) error {
	var failed []error
	for _, undo := range slices.Backward(undos) {
		failed = append(failed, mapApprovalsErr(undo()))
	}
	return errors.Join(failed...)
}

// CarryApproval copies the approval of the connection named from to the name to, for a rename of the
// connection whose config id is connectionID, in the vault unlocked in this process. The copy and the
// original both record connectionID, and the original stays until the caller revokes it once the rename is
// committed: a rename cut short leaves only an extra approval that names its connection. An approval already
// under to is replaced only when it records the same connectionID, the rest of such a rename; any other one
// fails with ErrApprovalTaken. Without an approval under from nothing is written and carried is false. undo
// takes back this call alone, without a passphrase, wherever nobody changed the approval since. It is nil when
// err is not.
func (v *Vault) CarryApproval(from, to, connectionID string) (carried bool, undo func() error, err error) {
	undo = func() error { return nil }
	err = v.changeApprovals(func(_ *document, approvals map[string]Approval) error {
		if taken, ok := approvals[to]; ok && (taken.ConnectionID == "" || taken.ConnectionID != connectionID) {
			return ErrApprovalTaken
		}
		if _, ok := approvals[from]; !ok {
			return nil
		}
		if err := v.adoptApprovals(); err != nil {
			return err
		}
		kitUndo, err := v.store.Copy(from, to, connectionID)
		switch {
		case errors.Is(err, kitapproval.ErrNotApproved):
			// Not taken over, since it never held.
			return nil
		case err != nil:
			return mapApprovalsErr(err)
		}
		carried = true
		if kitUndo != nil {
			undo = v.undoOf(kitUndo)
		}
		return nil
	})
	if err != nil {
		return false, nil, err
	}
	return carried, undo, nil
}

// carryRenamed gives the approvals of carry, each valid for its Before scope, their After scope, for the
// rename r of a credential whose entry ids are now after. It adds no approved use: the kit refuses an After
// scope that differs in anything but the name. undo takes it back; on an error nothing is carried. It runs
// within changeApprovals.
func (v *Vault) carryRenamed(r CredentialRename, carry []ScopeRename, after map[string]string) (
	undo func() error, err error) {
	if len(carry) == 0 {
		return func() error { return nil }, nil
	}
	if err := v.adoptApprovals(); err != nil {
		return nil, err
	}
	// The kit renames at paths every item of one change shares, so the connections that read the credential,
	// those that release it, and those that do both are one change each.
	type use struct{ reads, releases bool }
	groups := map[use][]kitapproval.RenameItem{}
	for _, c := range carry {
		id := after[c.After.Credential]
		key := use{c.Before.Credential == r.From, c.Before.releasesForward(r.From)}
		groups[key] = append(groups[key], kitapproval.RenameItem{Name: c.Before.Connection,
			NewName: c.After.Connection, Tag: c.ConnectionID, Old: stateOf(c.Before, id), New: stateOf(c.After, id)})
	}
	var undos []kitapproval.Undo
	for _, key := range []use{{true, false}, {false, true}, {true, true}} {
		items := groups[key]
		if len(items) == 0 {
			continue
		}
		change := kitapproval.NameChange{From: r.From, To: r.To}
		if key.reads {
			change.Paths = append(change.Paths, []string{"credential"})
		}
		if key.releases {
			change.Paths = append(change.Paths, []string{"forward", "*", "name"})
			// The forward credentials are sorted by name.
			change.Unordered = [][]string{{"forward"}}
		}
		kitUndo, err := v.store.Rename(change, items...)
		if err != nil {
			err = mapApprovalsErr(err)
			if undoErr := runUndos(undos); undoErr != nil {
				err = fmt.Errorf("%w; the approvals could not be put back as they were: %v", err, undoErr)
			}
			return nil, err
		}
		undos = append(undos, kitUndo)
	}
	return v.undoOf(undos...), nil
}
