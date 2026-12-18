package vault

import (
	"encoding/json"
	"maps"
	"reflect"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// keepEarlier copies the approvals an earlier release left in the document the passphrase just unlocked, when
// the key file held the X25519 key until this unlock, so this unlock moved the vault to a hybrid key, or would
// have but could not. That rests on what the passphrase decrypted alone, never on a file anyone who can write
// the directory can replace. Only this copy is ever taken over, so what the document on disk holds later
// adds nothing. Without such an unlock, or without approvals in its document, nothing is kept.
func (v *Vault) keepEarlier() {
	if !v.kv.UnlockedFromX25519() {
		return
	}
	doc, err := v.load()
	if err != nil || len(doc.Approvals) == 0 {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.earlier = doc.Approvals
}

// adoptable reports whether this process still keeps approvals of an earlier release to take over.
func (v *Vault) adoptable() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.earlier != nil
}

// dropEarlier ends the takeover of this process: it succeeded, or approvals.age exists.
func (v *Vault) dropEarlier() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.earlier = nil
}

// earlierIn returns the approvals of the copy keepEarlier made that doc still holds unchanged, so one revoked
// or altered in the document since counts for nothing.
func (v *Vault) earlierIn(doc *document) map[string]Approval {
	v.mu.Lock()
	defer v.mu.Unlock()
	out := map[string]Approval{}
	for name, approval := range v.earlier {
		if held, ok := doc.Approvals[name]; ok && reflect.DeepEqual(held, approval) {
			out[name] = approval
		}
	}
	return out
}

// adoptApprovals takes the approvals of earlierIn over into approvals.age, with their times and config ids,
// and then removes every approval from secrets.age; it does nothing once that is done. An approval whose
// fingerprint is not the one of its own recorded scope never held and is left out. Until approvals.age
// exists, a process that keeps nothing to take over leaves the document's approvals where they are; once it
// exists, they count for nothing and are removed, so a removal that fails revives none. The takeover rests on
// the proof a person gave this process. It runs within changeApprovals.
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
		given := map[string]kitapproval.Approval{}
		for name, approval := range v.earlierIn(doc) {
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
	v.dropEarlier()
	_, _, err = v.updatePending(func(doc *document, _ []kitvault.Pending) (bool, []string, error) {
		held := len(doc.Approvals) > 0
		doc.Approvals = nil
		return held, nil, nil
	}, kitvault.ExemptFromCheckpoints())
	return err
}

// dropFromDocument removes the approvals of connections from the document on disk, which then no process
// takes over, and returns the names it removed. It runs within changeApprovals.
func (v *Vault) dropFromDocument(connections []string) (dropped []string, err error) {
	_, _, err = v.updatePending(func(doc *document, _ []kitvault.Pending) (bool, []string, error) {
		dropped = nil
		left := maps.Clone(doc.Approvals)
		for _, name := range connections {
			if _, ok := left[name]; ok {
				delete(left, name)
				dropped = append(dropped, name)
			}
		}
		if len(dropped) > 0 {
			doc.Approvals = left
		}
		return len(dropped) > 0, nil, nil
	}, kitvault.ExemptFromCheckpoints())
	return dropped, err
}
