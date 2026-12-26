package vault

import (
	"os"
	"path/filepath"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// Status reports what qconnect vault status shows: no secret value ever appears in it.
type Status struct {
	State State
	Dir   string
	// Entries is the number of credentials the vault holds: 0 for a vault that does not exist yet, or -1
	// when it is locked or still has no passphrase, so nothing in it is read.
	Entries int
	// Pending is the number of entries waiting in pending, added or changed while the vault was locked.
	Pending int
	// Warning explains a state worth a person's attention, such as a vault without a passphrase, or "" otherwise.
	Warning string
	// KeyStale reports an encrypted vault that still has an X25519 key, which the next unlock with the
	// passphrase moves to a hybrid post-quantum key.
	KeyStale bool
	// RecoveryKey reports a vault that has a recovery key.
	RecoveryKey bool
	// ApprovalsMissing reports a vault without approvals; see Vault.ApprovalsMissing.
	ApprovalsMissing bool
}

// Status reports the vault's state without asking for a passphrase. A locked vault does not unlock to
// answer it: Entries is -1 and Pending still counts the entries that are waiting, since counting them needs
// no decryption.
func (v *Vault) Status() (Status, error) {
	kst, err := v.kv.Status()
	if err != nil {
		return Status{}, v.explainMove(err)
	}
	st := Status{State: kst.State, Dir: v.dir, Pending: kst.Pending, KeyStale: kst.Key == kitvault.KeyStale,
		RecoveryKey: kst.RecoveryKey != kitvault.KeyAbsent}
	// Only an explanation: a file that cannot be checked leaves it out rather than failing the status.
	st.ApprovalsMissing, _ = v.approvalsMissing(kst)
	switch kst.State {
	case StateAbsent:
		st.Pending = 0
		return st, nil
	case StateLocked:
		st.Entries = -1
		return st, nil
	case StateUnencrypted:
		st.Entries, st.Warning = -1, ErrNoPassphrase.Error()
		return st, nil
	}
	doc, err := v.load()
	if err != nil {
		return Status{}, err
	}
	st.Entries = len(doc.Entries)
	return st, nil
}

// ApprovalsMissing reports an encrypted vault that moved from its X25519 key to a hybrid key and has no
// approvals.age: no connection is approved, and the approvals given before have to be given again. It reads
// no secret and decides nothing, it only explains a refusal. A vault created with a hybrid key has no
// approvals.age until its first approval and is not reported.
func (v *Vault) ApprovalsMissing() (bool, error) {
	kst, err := v.kv.Status()
	if err != nil {
		return false, err
	}
	return v.approvalsMissing(kst)
}

func (v *Vault) approvalsMissing(kst kitvault.Status) (bool, error) {
	if kst.Key != kitvault.KeyCurrent {
		return false, nil
	}
	if _, err := os.Stat(filepath.Join(v.dir, previousFile)); isNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	exists, err := v.hasApprovalsFile()
	return !exists, err
}
