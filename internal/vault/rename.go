package vault

import (
	"errors"
	"fmt"
	"sort"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// ErrEntryTaken reports a credential rename onto a name the vault already holds an entry, or a pending write,
// for.
var ErrEntryTaken = errors.New("the vault holds secrets under the new credential name")

// ScopeRename is the scope of one connection before and after a credential it reads, or releases, is
// renamed; the connection keeps its name. ConnectionID is the config id of the connection, which the approval
// carried over records (see Approval).
type ScopeRename struct {
	Before, After Scope
	ConnectionID  string
}

// CredentialRename is what renaming the credential From to To changes in the vault. Entry renames the vault
// entry of From, a vault credential's, and records CredentialID, its config id, where the entry has none yet.
// Mark also records From as the entry's RenamedFrom, in the same write, for a rename whose configuration is
// not saved yet; without it the renamed entry carries no mark. Carry are the connections whose approvals
// follow the rename.
//
// Resume finishes a rename that stopped after the vault: the entry has the name To already and records
// CredentialID, and the vault holds no entry From. Pending writes for From are merged into it under To.
type CredentialRename struct {
	From, To, CredentialID string
	Entry, Resume, Mark    bool
	Carry                  []ScopeRename
}

// HasEntry reports whether the vault holds an entry for the credential name. It reads an unencrypted vault and
// one unlocked in this process; a locked one fails with ErrNotUnlocked.
func (v *Vault) HasEntry(name string) (bool, error) {
	doc, err := v.readDocument()
	if err != nil {
		return false, err
	}
	_, ok := doc.byName(name)
	return ok, nil
}

// EntryCredentialIDs returns the config id each entry of the vault records, by entry name; "" for an entry
// that records none. It reads an unencrypted vault and one unlocked in this process; a locked one fails with
// ErrNotUnlocked, and an absent one holds no entry.
func (v *Vault) EntryCredentialIDs() (map[string]string, error) {
	doc, err := v.readDocument()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(doc.Entries))
	for _, entry := range doc.Entries {
		out[entry.Name] = entry.CredentialID
	}
	return out, nil
}

// StoredRoles returns the roles each entry of the vault holds a secret for, by entry name, without any secret.
// It reads the vaults EntryCredentialIDs reads.
func (v *Vault) StoredRoles() (map[string]map[string]bool, error) {
	doc, err := v.readDocument()
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(doc.Entries))
	for _, entry := range doc.Entries {
		roles := make(map[string]bool, len(entry.Roles))
		for role := range entry.Roles {
			roles[role] = true
		}
		out[entry.Name] = roles
	}
	return out, nil
}

// readDocument returns the document of an unencrypted vault or one unlocked in this process, for reading; a
// locked vault fails with ErrNotUnlocked, and an absent one yields an empty document.
func (v *Vault) readDocument() (*document, error) {
	state, err := v.State()
	if err != nil {
		return nil, err
	}
	switch state {
	case StateAbsent:
		return newDocument(), nil
	case StateLocked:
		return nil, ErrNotUnlocked
	}
	return v.load()
}

// Names is what a vault knows by name and config id, without any secret: the config id each entry records,
// by entry name, and the config id each approval records, by connection name; "" where one records none.
// Renamed holds the RenamedFrom name of each entry that has one, by entry name, and nothing for the others.
// ApprovalCredentials holds the name of the credential each approval was given for, by connection name: what
// tells an approval that records no config id apart.
type Names struct {
	Entries             map[string]string `json:"entries"`
	Approvals           map[string]string `json:"approvals"`
	Renamed             map[string]string `json:"renamed,omitempty"`
	ApprovalCredentials map[string]string `json:"approval_credentials,omitempty"`
}

// KnownNames returns the Names of an unencrypted vault or one unlocked in this process; a locked one fails
// with ErrNotUnlocked. An unencrypted or absent vault binds no connection and has no approvals.
func (v *Vault) KnownNames() (Names, error) {
	doc, err := v.readDocument()
	if err != nil {
		return Names{}, err
	}
	approvals, err := v.Approvals()
	if err != nil && !errors.Is(err, ErrNotEncrypted) {
		return Names{}, err
	}
	names := Names{Entries: make(map[string]string, len(doc.Entries)),
		Approvals: make(map[string]string, len(approvals))}
	for _, entry := range doc.Entries {
		names.Entries[entry.Name] = entry.CredentialID
		if entry.RenamedFrom != "" {
			if names.Renamed == nil {
				names.Renamed = map[string]string{}
			}
			names.Renamed[entry.Name] = entry.RenamedFrom
		}
	}
	for name, approval := range approvals {
		names.Approvals[name] = approval.ConnectionID
		if approval.Scope.Credential != "" {
			if names.ApprovalCredentials == nil {
				names.ApprovalCredentials = map[string]string{}
			}
			names.ApprovalCredentials[name] = approval.Scope.Credential
		}
	}
	return names, nil
}

// resumable reports whether doc holds what r.Resume expects: the entry To with r.CredentialID and no entry
// From.
func (d *document) resumable(r CredentialRename) bool {
	entry, ok := d.byName(r.To)
	_, from := d.byName(r.From)
	return ok && !from && r.CredentialID != "" && entry.CredentialID == r.CredentialID
}

// PendingWrites counts the pending writes of an encrypted vault unlocked in this process by credential name:
// the writes another process queued while it found the vault locked, which this one merges on its next unlock.
// A locked vault fails with ErrNotUnlocked; any other has none.
func (v *Vault) PendingWrites() (map[string]int, error) {
	state, err := v.State()
	if err != nil {
		return nil, err
	}
	switch state {
	case StateLocked:
		return nil, ErrNotUnlocked
	case StateUnlocked:
	default:
		return map[string]int{}, nil
	}
	counts := map[string]int{}
	err = v.kv.ReadPending(func(pending []kitvault.Pending) error {
		for _, p := range pending {
			payload, err := decodePending(v.dir, p)
			if err != nil {
				return err
			}
			counts[payload.Name]++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

// RenameCredential applies r to an unencrypted vault or one unlocked in this process. The entry keeps its id
// and its secrets; nothing is copied. In an encrypted vault the pending writes for r.From are merged into the
// entry first and removed, and the approval of each connection in r.Carry is replaced by one for its After
// scope, but only where it is valid for its Before scope: an open approval stays as it is. It keeps the time
// it was given. It reports the connections whose approvals it carried, sorted.
//
// An entry or a pending write under r.To fails with ErrEntryTaken, a locked vault with ErrNotUnlocked, and
// nothing is written then. undo takes back this call alone, without a passphrase: the secrets byte for byte
// while nobody wrote them since, everything else only where this call changed it and nobody changed it since.
// It is nil when err is not.
func (v *Vault) RenameCredential(r CredentialRename) (carried []string, undo func() error, err error) {
	unchanged := func() error { return nil }
	state, err := v.State()
	if err != nil {
		return nil, nil, err
	}
	switch state {
	case StateLocked:
		return nil, nil, ErrNotUnlocked
	case StateUnencrypted:
		undo, _, err := v.update(func(doc *document) (bool, error) {
			if r.Resume && !doc.resumable(r) {
				return false, ErrEntryTaken
			}
			if _, taken := doc.byName(r.To); taken && !r.Resume {
				return false, ErrEntryTaken
			}
			// An unencrypted vault binds no connection, so there is no approval to carry.
			return !r.Resume && r.Entry && doc.renameEntry(r.From, r.To, r.CredentialID, r.mark()), nil
		})
		if err != nil {
			return nil, nil, err
		}
		return nil, undo, nil
	case StateUnlocked:
		return v.renameUnlocked(r)
	}
	return nil, unchanged, nil
}

// renameUnlocked renames in the vault unlocked in this process, the entry through the kit's Update: the
// document and the removal of the merged pending entries are one change, and its undo puts back the document
// file and exactly those entries, byte for byte, leaving every other pending entry, also one another process
// added, alone.
func (v *Vault) renameUnlocked(r CredentialRename) ([]string, func() error, error) {
	var carried []string
	var undo func() error
	err := v.changeApprovals(func(_ *document, approvals map[string]Approval) (err error) {
		carried, undo, err = v.renameWithApprovals(r, approvals)
		return err
	})
	return carried, undo, err
}

// renameWithApprovals is renameUnlocked with the approvals held. The entry is renamed first: a rename that
// stops before the approvals follow is one that resuming finishes or reverting puts back, and until then they
// release nothing.
func (v *Vault) renameWithApprovals(r CredentialRename, approvals map[string]Approval) ([]string, func() error, error) {
	undo, before, after, err := v.renameStored(r)
	if err != nil {
		return nil, nil, err
	}
	carry := r.valid(approvals, before, after)
	undoApprovals, err := v.carryRenamed(r, carry, after)
	if err != nil {
		if undoErr := undo(); undoErr != nil {
			err = fmt.Errorf("%w; the vault entry could not be put back as it was: %v", err, undoErr)
		}
		return nil, nil, err
	}
	var carried []string
	for _, c := range carry {
		carried = append(carried, c.After.Connection)
	}
	sort.Strings(carried)
	return carried, func() error { return errors.Join(undoApprovals(), undo()) }, nil
}

// valid returns the connections of r.Carry whose approval holds for their Before scope, with before and after
// as the entry ids around the rename.
func (r CredentialRename) valid(approvals map[string]Approval, before, after map[string]string) []ScopeRename {
	var out []ScopeRename
	for _, c := range r.Carry {
		approval, ok := approvals[c.Before.Connection]
		own := before[c.Before.Credential]
		if r.Resume && c.Before.Credential == r.From {
			own = before[r.To]
		}
		if ok && own != "" && own == after[c.After.Credential] &&
			FingerprintMatches(approval.Fingerprint, c.Before, own) {
			out = append(out, c)
		}
	}
	return out
}

// renameStored renames the entry and merges the pending writes for it, and returns the entry ids before and
// after.
func (v *Vault) renameStored(r CredentialRename) (undo func() error, before, after map[string]string, err error) {
	// Only the pending writes for the old name are merged, into the renamed entry; any other one stays
	// pending. A pending write left for the old name would bring its secrets back under that name on the
	// next unlock, so the kit takes the write back when it cannot remove the merged ones.
	undo, _, err = v.updatePending(func(next *document, pending []kitvault.Pending) (bool, []string, error) {
		if r.Resume && !next.resumable(r) {
			return false, nil, ErrEntryTaken
		}
		if _, taken := next.byName(r.To); taken && !r.Resume {
			return false, nil, ErrEntryTaken
		}
		merged, err := next.mergeEntries(v.dir, pending, func(p *pendingPayload) (bool, error) {
			if p.Name == r.To {
				return false, ErrEntryTaken
			}
			if !r.Entry || p.Name != r.From {
				return false, nil
			}
			if r.Resume {
				p.Name = r.To
			}
			return true, nil
		})
		if err != nil {
			return false, nil, err
		}

		before = next.ids()
		renamed := r.Entry && next.renameEntry(r.From, r.To, r.CredentialID, r.mark())
		after = next.ids()
		return renamed || len(merged) > 0, merged, nil
	})
	return undo, before, after, err
}

// renameEntry gives the entry named from the name to, keeping its id, its secrets and its times, and records
// credentialID where it has none. It sets the entry's RenamedFrom to renamedFrom, which clears a mark. It
// reports whether there was such an entry.
func (d *document) renameEntry(from, to, credentialID, renamedFrom string) bool {
	entry, ok := d.byName(from)
	if !ok {
		return false
	}
	entry.Name = to
	entry.RenamedFrom = renamedFrom
	if entry.CredentialID == "" {
		entry.CredentialID = credentialID
	}
	d.Entries[entry.ID] = entry
	return true
}

// mark is the RenamedFrom a rename leaves on the entry.
func (r CredentialRename) mark() string {
	if r.Mark {
		return r.From
	}
	return ""
}

// ClearRenameMarker removes the RenamedFrom mark of the entry named name from an unencrypted vault or one
// unlocked in this process, in one write. It writes nothing where the entry is absent or has no mark; a locked
// vault fails with ErrNotUnlocked.
func (v *Vault) ClearRenameMarker(name string) error {
	state, err := v.State()
	if err != nil {
		return err
	}
	switch state {
	case StateLocked:
		return ErrNotUnlocked
	case StateUnencrypted, StateUnlocked:
		_, _, err := v.update(func(doc *document) (bool, error) {
			return doc.clearMark(name), nil
		})
		return err
	}
	return nil
}

// clearMark removes the RenamedFrom of the entry named name and reports whether it had one.
func (d *document) clearMark(name string) bool {
	entry, ok := d.byName(name)
	if !ok || entry.RenamedFrom == "" {
		return false
	}
	entry.RenamedFrom = ""
	d.Entries[entry.ID] = entry
	return true
}
