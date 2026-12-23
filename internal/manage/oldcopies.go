package manage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// CopyCleanup is what deleting old copies of the vault from the backups directory did. Warning is the redacted
// failure to delete one, which undoes nothing, and "" otherwise.
type CopyCleanup struct {
	Deleted int
	Warning string
}

// copyStamp is what BackupCopy appends to the name of the file it copies.
var copyStamp = regexp.MustCompile(`^-\d{8}T\d{6}Z-\d{3}\.bak$`)

// RemovePlainCopies deletes the unencrypted copies of the vault once a person set or gave its passphrase in
// this process and the encrypted vault reads back. Every surface calls it after what may have asked for one,
// so without a passphrase it reads no file.
func (s *Service) RemovePlainCopies() CopyCleanup {
	if v := s.vault(); v == nil || !v.PassphraseProven() {
		return CopyCleanup{}
	}
	v := s.encryptedVaultBeside()
	if v == nil || !v.TakePassphraseProof() || v.ReadBack() != nil {
		return CopyCleanup{}
	}
	return s.removeCopies([]string{vault.PlainFileName}, nil)
}

// removeOlderCopies deletes every encrypted copy of the vault but own, those of the change that just
// succeeded. It runs under the configuration's lock, so no other change is taking copies meanwhile.
func (s *Service) removeOlderCopies(own []string) CopyCleanup {
	if s.encryptedVaultBeside() == nil {
		return CopyCleanup{}
	}
	return s.removeCopies(vault.EncryptedFileNames(), own)
}

// keepNewestCopies records the vault copies of a successful rename in res and, unless it renamed a service,
// deletes the older ones.
func (s *Service) keepNewestCopies(res *RenameResult, kind string, copies []string) {
	res.VaultCopies = copies
	if kind == RenameService {
		return
	}
	cleanup := s.removeOlderCopies(copies)
	res.DeletedCopies = cleanup.Deleted
	if cleanup.Warning != "" {
		res.Warnings = append(res.Warnings, cleanup.Warning)
	}
}

// encryptedVaultBeside is the vault beside the configuration if it has a passphrase, nil otherwise.
func (s *Service) encryptedVaultBeside() *vault.Vault {
	v := s.vault()
	if v == nil || s.store == nil || v.Dir() != vault.New(filepath.Dir(s.store.Path())).Dir() {
		return nil
	}
	if state, err := v.State(); err != nil || state != vault.StateLocked && state != vault.StateUnlocked {
		return nil
	}
	return v
}

// removeCopies deletes the copies of the files named, but those in keep. Only a regular file in a real
// backups directory goes; no link is followed.
func (s *Service) removeCopies(files, keep []string) CopyCleanup {
	var res CopyCleanup
	dir := filepath.Join(filepath.Dir(s.store.Path()), "backups")
	warn := func(err error) {
		res.Warning = s.redact(fmt.Sprintf("warning: old copies of the vault in %s could not be deleted: %v", dir, err))
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return res
	}
	if err == nil && !info.IsDir() {
		err = errors.New("it is not a directory")
	}
	if err != nil {
		warn(err)
		return res
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		warn(err)
		return res
	}
	for _, e := range entries {
		kept := slices.ContainsFunc(keep, func(path string) bool { return filepath.Base(path) == e.Name() })
		if kept || !isCopyOf(e.Name(), files) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		switch err := os.Remove(path); {
		case err == nil:
			res.Deleted++
		case !errors.Is(err, os.ErrNotExist):
			warn(err)
		}
	}
	return res
}

// isCopyOf says whether name is that of a copy of one of files.
func isCopyOf(name string, files []string) bool {
	return slices.ContainsFunc(files, func(file string) bool {
		rest, ok := strings.CutPrefix(name, file)
		return ok && copyStamp.MatchString(rest)
	})
}
