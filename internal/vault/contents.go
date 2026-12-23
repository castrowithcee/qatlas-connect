package vault

import (
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// Contents is what a vault process serves of the vault on disk.
type Contents struct {
	// Secrets holds every role of every credential.
	Secrets  map[string]map[string]string
	Bindings Bindings
	Names    Names
	// ApprovalsFile reports that approvals.age exists, which then alone says what is approved.
	ApprovalsFile bool
}

// FilesState identifies the bytes of every file ReadContents reads. It is taken from the files as they are,
// without decrypting any. Sizes and times would miss a file replaced by one of the same size within the
// resolution of the file system's clock; an encrypted file never has the same bytes twice.
type FilesState [sha256.Size]byte

// FilesStateOf returns the state of the files of the vault directory dir.
func FilesStateOf(dir string) (FilesState, error) {
	h := sha256.New()
	for _, name := range []string{recipientFile, keyFile, secretsFile, approvalsFile} {
		if err := hashFile(h, dir, name); err != nil {
			return FilesState{}, err
		}
	}
	// Its presence alone switches the vault; its bytes are secrets.
	if _, err := os.Lstat(filepath.Join(dir, plainFile)); err == nil {
		h.Write([]byte(plainFile))
	} else if !isNotExist(err) {
		return FilesState{}, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, pendingDir))
	if err != nil && !isNotExist(err) {
		return FilesState{}, err
	}
	for _, e := range entries {
		// What the kit takes for a pending entry; a temporary file of a write under way is none.
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !strings.HasSuffix(e.Name(), ".age") {
			continue
		}
		if err := hashFile(h, dir, filepath.Join(pendingDir, e.Name())); err != nil {
			return FilesState{}, err
		}
	}
	return FilesState(h.Sum(nil)), nil
}

// hashFile adds the file name of dir to h, a missing one as missing. Name and content go with their length,
// so no two sets of files read the same.
func hashFile(h hash.Hash, dir, name string) error {
	var data []byte
	err := fileretry.Do(func() (err error) {
		data, err = os.ReadFile(filepath.Join(dir, name))
		return err
	}, fileretry.Options{Transient: fileretry.Transient})
	if err != nil && !isNotExist(err) {
		return err
	}
	size := int64(len(data))
	if err != nil {
		size = -1
	}
	for _, part := range []struct {
		size int64
		data []byte
	}{{int64(len(name)), []byte(name)}, {size, data}} {
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(part.size)))
		h.Write(part.data)
	}
	return nil
}

// ReadContents reads the encrypted vault in dir, opened with key as OpenWithKey opens it, for a vault process
// that serves it. It reads the document, the pending entries and the approvals under the locks their writers
// take, so it never mixes two states. It approves nothing and writes nothing: the pending entries count as an
// unlock would merge them, but stay until the next write or unlock merges them, so whoever queued one for a
// change that then failed can still take it back.
//
// The state it returns was taken before the files were read: a write in between makes the files differ from
// it, never pass for it.
//
// earlier holds the fingerprints the process holds since its vault was unlocked, by connection. They count
// only until approvals.age exists, and only where the document still holds the same approval, which an earlier
// release left there and the unlock could not take over (see keepEarlier).
func ReadContents(dir string, key *kitvault.Key, earlier map[string]string) (Contents, FilesState, error) {
	v, err := OpenWithKey(dir, key)
	if err != nil {
		return Contents{}, FilesState{}, err
	}
	defer v.Forget()
	unlock, err := v.lockApprovals()
	if err != nil {
		return Contents{}, FilesState{}, err
	}
	defer unlock()
	state, err := FilesStateOf(dir)
	if err != nil {
		return Contents{}, FilesState{}, err
	}
	var doc *document
	if _, _, err := v.updatePending(func(now *document, pending []kitvault.Pending) (bool, []string, error) {
		doc = now
		_, err := doc.mergeEntries(dir, pending, nil)
		return false, nil, err
	}); err != nil {
		return Contents{}, FilesState{}, err
	}
	exists, err := v.hasApprovalsFile()
	if err != nil {
		return Contents{}, FilesState{}, err
	}
	approvals, err := v.approvalsWith(doc)
	if err != nil {
		return Contents{}, FilesState{}, err
	}
	contents := Contents{Secrets: doc.secrets(), Bindings: doc.bindings(approvals), Names: doc.names(approvals),
		ApprovalsFile: exists}
	if !exists {
		for name, approval := range doc.Approvals {
			if approval.Fingerprint != "" && earlier[name] == approval.Fingerprint {
				contents.Bindings.Approvals[name] = approval.Fingerprint
			}
		}
	}
	return contents, state, nil
}
