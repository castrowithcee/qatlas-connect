package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// newRecoveryKey gives v a recovery key and returns it.
func newRecoveryKey(t *testing.T, v *Vault, passphrase string) string {
	t.Helper()
	key, err := v.NewRecoveryKey(passphrase)
	if err != nil || key == "" || !v.HasRecoveryKey() {
		t.Fatalf("NewRecoveryKey() = a key %v, %v, has one %v", key != "", err, v.HasRecoveryKey())
	}
	return key
}

// A vault of an earlier release, one with a hybrid key from the start and one its unlock moves to one, gets a
// recovery key. That sets a new passphrase, twice, and nothing else changes: every secret, approval, agent token
// and setting is there, and the former passphrase opens nothing.
func TestRecoveryKeySetsANewPassphrase(t *testing.T) {
	for _, release := range []string{"v3.10.0", "v3.11.0"} {
		t.Run(release, func(t *testing.T) {
			v, meta := copyCompat(t, release, "encrypted", false)
			key := newRecoveryKey(t, v, meta.Passphrase)
			approveCompat(t, v, meta, release)
			home := filepath.Dir(v.Dir())
			for _, step := range []struct{ former, next, typed string }{
				{meta.Passphrase, "second-phrase", key},
				{"second-phrase", "third-phrase", "  " + strings.ToLower(key[:20]) + " " + key[20:] + "\n"},
			} {
				before := filesOf(t, v.Dir())
				reset := New(home)
				if err := reset.ResetPassphrase(step.typed, step.next); err != nil {
					t.Fatalf("ResetPassphrase() = %v", err)
				}
				after := filesOf(t, v.Dir())
				if bytes.Equal(before[keyFile], after[keyFile]) {
					t.Error("the key file did not change")
				}
				delete(before, keyFile)
				delete(after, keyFile)
				if !sameFiles(before, after) {
					t.Error("another file than the key file changed")
				}
				if _, err := New(home).Unlock(step.former); !errors.Is(err, ErrWrongPassphrase) {
					t.Fatalf("Unlock(former passphrase) = %v, want ErrWrongPassphrase", err)
				}
				opened := New(home)
				if _, err := opened.Unlock(step.next); err != nil {
					t.Fatal(err)
				}
				wantCompatContent(t, opened, meta)
			}
		})
	}
}

// A mistyped, foreign, replaced or removed recovery key changes no file, and no error repeats it.
func TestARecoveryKeyThatIsNotTheVaultsChangesNothing(t *testing.T) {
	const passphrase = "s3cret-phrase"
	foreign := newRecoveryKey(t, tokenVault(t), passphrase)
	v := tokenVault(t)
	replaced := newRecoveryKey(t, v, passphrase)
	current := newRecoveryKey(t, v, passphrase)
	refused := func(name, key string, want error) {
		t.Helper()
		before := filesOf(t, v.Dir())
		err := New(filepath.Dir(v.Dir())).ResetPassphrase(key, "other-phrase")
		if !errors.Is(err, want) || strings.Contains(err.Error(), key) {
			t.Errorf("%s: ResetPassphrase() is not the plain refusal %q", name, want)
		}
		if !sameFiles(before, filesOf(t, v.Dir())) {
			t.Errorf("%s: a file changed", name)
		}
	}
	refused("mistyped", "not-a-recovery-key", ErrWrongRecoveryKey)
	refused("the passphrase", passphrase, ErrWrongRecoveryKey)
	refused("foreign", foreign, ErrWrongRecoveryKey)
	refused("replaced", replaced, ErrWrongRecoveryKey)
	if err := v.ResetPassphrase(current, ""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Errorf("ResetPassphrase(\"\") = %v, want ErrEmptyPassphrase", err)
	}
	if err := v.RemoveRecoveryKey(passphrase); err != nil || v.HasRecoveryKey() {
		t.Fatalf("RemoveRecoveryKey() = %v, has one %v", err, v.HasRecoveryKey())
	}
	refused("removed", current, ErrNoRecoveryKey)
}

// Making and removing a recovery key takes the passphrase, also in a process that holds the vault open.
func TestRecoveryKeyNeedsThePassphrase(t *testing.T) {
	v := tokenVault(t)
	opened, err := OpenWithKey(v.Dir(), testKey(t, v))
	if err != nil {
		t.Fatal(err)
	}
	newRecoveryKey(t, v, "s3cret-phrase")
	before := filesOf(t, v.Dir())
	for name, vault := range map[string]*Vault{"unlocked": v, "locked": New(filepath.Dir(v.Dir())), "opened with its key": opened} {
		if key, err := vault.NewRecoveryKey("wrong-phrase"); !errors.Is(err, ErrWrongPassphrase) || key != "" {
			t.Errorf("%s: NewRecoveryKey(wrong) = %v", name, err)
		}
		if err := vault.RemoveRecoveryKey("wrong-phrase"); !errors.Is(err, ErrWrongPassphrase) {
			t.Errorf("%s: RemoveRecoveryKey(wrong) = %v", name, err)
		}
	}
	if !sameFiles(before, filesOf(t, v.Dir())) {
		t.Error("a file changed without the passphrase")
	}
	if _, err := New(t.TempDir()).NewRecoveryKey("s3cret-phrase"); !errors.Is(err, ErrNotEncrypted) {
		t.Errorf("NewRecoveryKey() without a vault = %v, want ErrNotEncrypted", err)
	}
}

// Resetting the passphrase renews a machine key in use, but none a lock removed. It neither unlocks the vault
// for the caller nor proves a person.
func TestResetPassphraseRenewsTheMachineKey(t *testing.T) {
	v, path := keptVault(t)
	recovery := newRecoveryKey(t, v, "s3cret-phrase")
	earlier := readKey(t, path)
	reset := New(filepath.Dir(v.Dir()))
	if err := reset.ResetPassphrase(recovery, "other-phrase"); err != nil {
		t.Fatal(err)
	}
	if opensWith(t, v.Dir(), earlier) || !opensWith(t, v.Dir(), readKey(t, path)) {
		t.Error("the machine key was not renewed")
	}
	if state, err := reset.State(); err != nil || state != StateLocked {
		t.Errorf("State() after the reset = %v, %v, want locked", state, err)
	}
	if reset.TakePassphraseProof() || reset.adminProof() != (kitapproval.Admin{}) {
		t.Error("the recovery key counted as the passphrase")
	}

	if err := New(filepath.Dir(v.Dir())).RemoveMachineKey(); err != nil {
		t.Fatal(err)
	}
	if err := reset.ResetPassphrase(recovery, "third-phrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a machine key a lock removed is back: %v", err)
	}
}

// A release that does not know the file of the recovery key opens the vault as before.
func TestAnEarlierReleaseOpensAVaultWithARecoveryKey(t *testing.T) {
	v := tokenVault(t)
	newRecoveryKey(t, v, "s3cret-phrase")
	earlier := options(v.Dir())
	earlier.Files.RecoveryKey = ""
	kv, err := kitvault.New(earlier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kv.Unlock("s3cret-phrase"); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	if st, err := v.Status(); err != nil || !st.RecoveryKey {
		t.Errorf("Status() = recovery key %v, %v, want one", st.RecoveryKey, err)
	}
}

// A vault set aside takes its recovery key with it, so the new vault has none and the earlier one still has its own.
func TestEncryptSetsTheRecoveryKeyAside(t *testing.T) {
	old := tokenVault(t)
	key := newRecoveryKey(t, old, "s3cret-phrase")
	v := besidePlain(t, old)
	if err := v.Encrypt("new-phrase"); err != nil {
		t.Fatal(err)
	}
	if v.HasRecoveryKey() {
		t.Error("the new vault has the recovery key of the earlier one")
	}
	dirs := v.EarlierVaults()
	if len(dirs) != 1 {
		t.Fatalf("EarlierVaults() = %v, want one", dirs)
	}
	earlier := newAt(dirs[0])
	if err := earlier.ResetPassphrase(key, "other-phrase"); err != nil {
		t.Fatalf("ResetPassphrase() of the earlier vault = %v", err)
	}
	if _, err := earlier.Unlock("other-phrase"); err != nil {
		t.Fatal(err)
	}
	mustValue(t, earlier, "gh-a", "token", "synthetic-a")
}
