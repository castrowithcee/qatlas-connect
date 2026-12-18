package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	"github.com/castrowithcee/qatlas-kit/configfile"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// machineKeyFile holds the vault's private key encrypted to its machine key. It opens nothing without the
// machine key, which is kept outside the vault directory (see MachineKeyPath).
const machineKeyFile = "machine.age"

// MachineKeyFile is the name of machineKeyFile, for the copies of the vault's files a backup makes: none
// carries it, so no backup puts back a machine key the vault took away since.
const MachineKeyFile = machineKeyFile

// ErrKeepUnlockedNeedsPassphrase refuses to keep the vault unlocked without a person who gave the passphrase.
var ErrKeepUnlockedNeedsPassphrase = errors.New("keeping the vault unlocked needs the passphrase")

// errMachineKeyPlace reports that the machine key has no place: there is no home directory, or a test binary
// would reach one outside the temporary directory.
var errMachineKeyPlace = errors.New("the machine key has no place in the user's state directory")

// errMachineKeyAccess refuses a machine key file others can reach or that is no regular file.
var errMachineKeyAccess = errors.New("the machine key file is not private to this user; it is not used")

// MachineKeyPath returns the file that keeps the machine key of the vault in vaultDir, as Dir reports it:
// one file per vault in the user's state directory, outside the vault directory and the configuration, so no
// copy of either carries it. It is ~/.local/state/qatlas-connect on Linux and other Unix systems,
// ~/Library/Application Support/qatlas-connect on macOS and %USERPROFILE%\AppData\Local\qatlas-connect on
// Windows.
func MachineKeyPath(vaultDir string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errMachineKeyPlace
	}
	dir := filepath.Join(home, ".local", "state", "qatlas-connect")
	switch runtime.GOOS {
	case "darwin":
		dir = filepath.Join(home, "Library", "Application Support", "qatlas-connect")
	case "windows":
		dir = filepath.Join(home, "AppData", "Local", "qatlas-connect")
	}
	// A test never reaches the home of the person who runs it.
	if testing.Testing() && !strings.HasPrefix(dir, filepath.Clean(os.TempDir())+string(filepath.Separator)) {
		return "", errMachineKeyPlace
	}
	// The name hashes the vault's absolute path the way its process channel does, so two vaults never share it.
	name, err := kitvaultproc.SocketBase("machine-key-", vaultDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// hasMachineKey reports whether the vault holds a key file for a machine key. Without one, no machine key
// opens it and nothing outside the vault directory is touched.
func (v *Vault) hasMachineKey() bool {
	_, err := os.Lstat(filepath.Join(v.dir, machineKeyFile))
	return err == nil
}

// KeepsMachineKey reports whether the vault has a machine key in use: its key file in the vault and the file
// that keeps the machine key. After a lock the second is gone; the first is not looked for outside the vault
// unless it is there.
func (v *Vault) KeepsMachineKey() bool {
	if !v.hasMachineKey() {
		return false
	}
	path, err := MachineKeyPath(v.dir)
	if err != nil {
		return false
	}
	_, err = os.Lstat(path)
	return err == nil
}

// syncMachineKey takes the machine key of the vault unlocked in this process away while its settings do not
// keep it unlocked, and also a key file in the vault whose machine key a lock removed. With renew it gives a
// vault kept unlocked a new machine key; the new key replaces the earlier one, so a copy of that one opens
// nothing any more. Without renew a machine key in use stays as it is, so no unlock that only proves the
// passphrase brings back a machine key a lock removed.
func (v *Vault) syncMachineKey(renew bool) error {
	settings, err := v.Settings()
	if err != nil && !errors.Is(err, ErrSettingsUntrusted) {
		return err
	}
	if !settings.KeepUnlocked || !renew && !v.KeepsMachineKey() {
		return v.RemoveMachineKey()
	}
	if !renew {
		return nil
	}
	path, err := MachineKeyPath(v.dir)
	if err != nil {
		return err
	}
	key, err := v.kv.NewMachineKey()
	if err != nil {
		return err
	}
	defer clear(key)
	return writeMachineKey(path, key)
}

// UnlockForVaultProcess is Unlock by a person who unlocks the vault to hand it to a vault process, as
// 'qconnect vault unlock' and the terminal interface do: for a vault kept unlocked, also one locked since, it
// makes a new machine key. A machine key that cannot be made leaves the vault to the passphrase; the unlock
// stands.
func (v *Vault) UnlockForVaultProcess(passphrase string) (merged int, err error) {
	if merged, err = v.Unlock(passphrase); err == nil {
		_ = v.syncMachineKey(true)
	}
	return merged, err
}

// RemoveMachineKey takes the vault's machine key away, as locking the vault does: the file that keeps it
// and, for a vault unlocked in this process, also the vault's key file for it. A vault locked here keeps
// that key file until the next unlock with the passphrase removes or replaces it.
func (v *Vault) RemoveMachineKey() error {
	if !v.hasMachineKey() {
		return nil
	}
	if state, err := v.State(); err == nil && state == StateUnlocked {
		if err := v.kv.RemoveMachineKey(); err != nil {
			return err
		}
	}
	return removeMachineKeyFile(v.dir)
}

// UnlockWithMachineKey unlocks the locked vault with its machine key, for a vault process that holds it
// without a person. Only the vault's own sealed settings decide whether it may: where they do not keep the
// vault unlocked, whatever machine key is found is taken away and the vault stays locked. It reports
// whether the vault is unlocked now; false with a nil error means there is no machine key to use. A vault
// unlocked this way proves no person: approving still needs the passphrase.
func (v *Vault) UnlockWithMachineKey() (bool, error) {
	if state, err := v.State(); err != nil || state != StateLocked || !v.hasMachineKey() {
		return false, err
	}
	path, err := MachineKeyPath(v.dir)
	if err != nil {
		return false, err
	}
	key, err := readMachineKey(path)
	if err != nil || key == nil {
		return false, err
	}
	defer clear(key)
	v.setAdmin(kitapproval.Admin{})
	if _, err := v.kv.UnlockWithMachineKey(key); err != nil {
		return false, mapDocumentErr(err)
	}
	if settings, _ := v.Settings(); settings.KeepUnlocked {
		return true, nil
	}
	err = v.RemoveMachineKey()
	v.Forget()
	return false, err
}

// removeMachineKeyFile removes the file that keeps the machine key of the vault in vaultDir.
func removeMachineKeyFile(vaultDir string) error {
	path, err := MachineKeyPath(vaultDir)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("the machine key file cannot be removed")
	}
	return nil
}

// writeMachineKey replaces the machine key file at path with key, private to this user in a directory of
// its own.
func writeMachineKey(path string, key []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errors.New("the directory of the machine key cannot be created")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o700); err != nil {
			return errors.New("the directory of the machine key cannot be made private")
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("the earlier machine key file cannot be replaced")
	}
	if err := configfile.WriteNewPrivateFile(path, key); err != nil {
		return errors.New("the machine key file cannot be written")
	}
	return nil
}

// readMachineKey reads the machine key file at path; nil without an error where there is none. A file
// others can reach, or anything but a regular file, is refused.
func readMachineKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errMachineKeyAccess
	}
	if !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return nil, errMachineKeyAccess
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, errMachineKeyAccess
	}
	return key, nil
}
