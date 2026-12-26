package vault

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

const (
	// earlierPrefix begins the name of a directory below the vault that keeps the files of an earlier key.
	earlierPrefix = "earlier-"
	// earlierPartDir is that directory while it is being filled, so an interrupted setAside goes on in it.
	earlierPartDir = ".earlier.part"
)

// earlierNames are the files and the directory of an encrypted vault, everything its key belongs to, in the order
// they are moved aside. The recipient goes first, since nothing opens or adds to the rest without it, and the key
// last, since a new vault is made only where there is none: a move cut short leaves a locked vault nobody writes to.
func earlierNames() []string {
	return []string{recipientFile, secretsFile, pendingDir, approvalsFile, tokensFile, settingsFile, bridgeFile,
		previousFile, machineKeyFile, RecoveryKeyFile, keyFile}
}

// EarlierVaults returns the directories below the vault directory that Encrypt and StartOver moved the files of
// an earlier encrypted vault to. Each is a vault of its own that its earlier passphrase opens.
func (v *Vault) EarlierVaults() []string {
	entries, err := os.ReadDir(v.dir)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), earlierPrefix) {
			dirs = append(dirs, filepath.Join(v.dir, e.Name()))
		}
	}
	return dirs
}

// setAside moves every file of an earlier key that lies beside the plaintext document into a directory of its
// own, before a new key is made: left in place, such a file would keep the new vault from opening, or be
// overwritten and lost. It moves nothing beside a plaintext document that Encrypt could not take over, and
// creates no directory where there is nothing to move. A run that was interrupted is finished by the next one.
func (v *Vault) setAside() error {
	unlock, err := v.lockFile(writeLockFile)
	if err != nil {
		return err
	}
	defer unlock()
	if state, err := v.State(); err != nil || state != StateUnencrypted {
		return err
	}
	plain, err := v.kv.Document()
	if err != nil {
		return mapDocumentErr(err)
	}
	_, err = decodeDocument(filepath.Join(v.dir, plainFile), plain)
	clear(plain)
	if err != nil {
		return err
	}
	if err := v.moveEarlier(); err != nil {
		return err
	}
	return v.keepEarlierPart(v.earlierPart())
}

func (v *Vault) earlierPart() string { return filepath.Join(v.dir, earlierPartDir) }

// moveEarlier moves every file of an earlier key into the directory earlierPart, which keepEarlierPart then names.
// The caller holds the write lock.
func (v *Vault) moveEarlier() error {
	if err := v.checkMovable(); err != nil {
		return err
	}
	part := v.earlierPart()
	names, err := v.earlierHere(part)
	if err != nil || len(names) == 0 {
		return err
	}
	if err := makeEarlierPart(part); err != nil {
		return err
	}
	for _, name := range names {
		if name == machineKeyFile {
			// The machine key goes as on a lock: the vault set aside opens for a person alone. Until the recipient
			// moved, it may be the last key that opens the vault. A value that holds the vault open would take the
			// write lock a second time.
			if err := newAt(v.dir).RemoveMachineKey(); err != nil && !errors.Is(err, errMachineKeyPlace) {
				path, _ := MachineKeyPath(v.dir)
				return fmt.Errorf("%w; delete %s yourself, then try again", err, path)
			}
		}
		if err := renameFile(filepath.Join(v.dir, name), filepath.Join(part, name)); err != nil {
			return fmt.Errorf("cannot move %s aside: %w", name, err)
		}
	}
	return nil
}

// checkMovable refuses a relative link among the files to move, which would lead nowhere from another directory.
func (v *Vault) checkMovable() error {
	for _, name := range earlierNames() {
		path := filepath.Join(v.dir, name)
		if target, err := os.Readlink(path); err == nil && !filepath.IsAbs(target) {
			return fmt.Errorf("%s is a relative link, which would lead nowhere once it moves, so the vault stays where it "+
				"is; replace it with the file itself or an absolute link", path)
		}
	}
	return nil
}

// makeEarlierPart makes the directory part below the vault directory, whose access control list Windows passes
// on. One that is there already is taken over, but never a link that leads elsewhere.
func makeEarlierPart(part string) error {
	if err := os.Mkdir(part, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("cannot create %s: %w", part, err)
	}
	info, err := os.Lstat(part)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory; remove it", part)
	}
	return os.Chmod(part, 0o700)
}

// earlierHere returns the names of the files of an earlier key in the vault directory. What an interrupted run
// moved to part belongs to another key than a file of the same name here, so part gets its lasting name then.
func (v *Vault) earlierHere(part string) ([]string, error) {
	cutShort := v.createCutShort(part)
	var names []string
	for _, name := range earlierNames() {
		if found, err := holdsFile(filepath.Join(v.dir, name)); err != nil {
			return nil, err
		} else if !found {
			continue
		}
		if cutShort && (name == recipientFile || name == secretsFile) {
			continue
		}
		names = append(names, name)
		if cutShort || exists(part, name) {
			if err := v.keepEarlierPart(part); err != nil {
				return nil, err
			}
		}
	}
	return names, nil
}

// createCutShort reports that part holds a whole earlier vault and that the recipient here, perhaps with an empty
// document, is what an interrupted Create of the next one wrote. It holds nothing, and the next Create replaces it.
func (v *Vault) createCutShort(part string) bool {
	return exists(part, keyFile) && exists(part, recipientFile) && exists(v.dir, recipientFile) &&
		!exists(v.dir, keyFile) && !exists(v.dir, plainFile)
}

func exists(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, name))
	return err == nil
}

// keepEarlierPart gives the filled directory part its lasting name, and removes an empty one. It does nothing
// where there is none.
func (v *Vault) keepEarlierPart(part string) error {
	entries, err := os.ReadDir(part)
	if isNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return os.Remove(part)
	}
	name := earlierPrefix + time.Now().UTC().Format("20060102T150405Z") + "-" + newID()[:8]
	if err := renameFile(part, filepath.Join(v.dir, name)); err != nil {
		return fmt.Errorf("cannot name the directory of the earlier vault: %w", err)
	}
	return nil
}

// holdsFile reports whether path exists and is not an empty directory.
func holdsFile(path string) (bool, error) {
	info, err := os.Lstat(path)
	if isNotExist(err) {
		return false, nil
	}
	if err != nil || !info.IsDir() {
		return err == nil, err
	}
	entries, err := os.ReadDir(path)
	return len(entries) > 0, err
}

func renameFile(from, to string) error {
	return fileretry.Do(func() error { return rename(from, to) }, fileretry.Options{Transient: fileretry.Transient})
}

// rename is os.Rename; a test replaces it to cut a move short.
var rename = os.Rename
