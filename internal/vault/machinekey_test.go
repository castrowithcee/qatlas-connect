package vault

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	kitapproval "github.com/castrowithcee/qatlas-kit/approval"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// machineKeyHome gives the test a home of its own, where the machine key is kept.
func machineKeyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

// keptVault returns a vault below a fresh configuration directory that is kept unlocked, unlocked in this
// process by the person who created it, and its machine key file.
func keptVault(t *testing.T) (*Vault, string) {
	t.Helper()
	machineKeyHome(t)
	v := tokenVault(t)
	settings := DefaultSettings()
	settings.KeepUnlocked = true
	if err := v.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings(keep unlocked) = %v", err)
	}
	path, err := MachineKeyPath(v.Dir())
	if err != nil {
		t.Fatal(err)
	}
	return v, path
}

// opensWith reports whether key, the text of a machine key, opens the vault in dir, asked of the kit itself.
func opensWith(t *testing.T, dir string, key []byte) bool {
	t.Helper()
	kv, err := kitvault.New(options(dir))
	if err != nil {
		t.Fatal(err)
	}
	_, err = kv.UnlockWithMachineKey(key)
	kv.Forget()
	return err == nil
}

func readKey(t *testing.T, path string) []byte {
	t.Helper()
	key, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the machine key file cannot be read: %v", err)
	}
	return key
}

// A vault kept unlocked writes its settings in a schema of its own; one that is not keeps the schema an
// earlier release reads, and a keep_unlocked smuggled into that schema counts for nothing.
func TestKeepUnlockedIsSealedAndOlderReleasesReadTheRest(t *testing.T) {
	machineKeyHome(t)
	v := tokenVault(t)
	settings := DefaultSettings()
	settings.MaxUnlock = time.Hour
	for _, keep := range []bool{true, false} {
		settings.KeepUnlocked = keep
		if err := v.SetSettings(settings); err != nil {
			t.Fatalf("SetSettings(keep %v) = %v", keep, err)
		}
		var doc map[string]any
		if err := json.Unmarshal(readSealed(t, v, settingsFile), &doc); err != nil {
			t.Fatal(err)
		}
		_, named := doc["keep_unlocked"]
		if wantSchema := map[bool]float64{true: 3, false: 2}[keep]; doc["schema"] != wantSchema || named != keep {
			t.Fatalf("keep %v: settings.age = %v, want schema %v", keep, doc, wantSchema)
		}
		wantSettings(t, v, settings, nil)
	}
	if idle, maxUnlock := settings.Limits(); idle != settings.IdleTimeout || maxUnlock != time.Hour {
		t.Fatalf("Limits() = %v, %v, want the settings' own", idle, maxUnlock)
	}
	settings.KeepUnlocked = true
	if idle, maxUnlock := settings.Limits(); idle < 50*365*24*time.Hour || maxUnlock != 0 {
		t.Fatalf("Limits() of a vault kept unlocked = %v, %v, want no limit", idle, maxUnlock)
	}

	recipient, _ := v.Recipient()
	writeSettings(t, v, recipient, signed(t, v, settingsDocument{Schema: 2, UpdateHandover: "handover",
		IdleTimeoutNS: int64(time.Hour), AdminTimeoutNS: 0, RetentionDays: 1, KeepUnlocked: true}))
	if got, err := v.Settings(); err != nil || got.KeepUnlocked {
		t.Fatalf("Settings() of schema 2 naming keep_unlocked = %+v, %v, want it ignored", got, err)
	}
}

// Keeping the vault unlocked is turned on only after a person gave the passphrase in this process.
func TestKeepUnlockedNeedsThePassphrase(t *testing.T) {
	v, _ := keptVault(t)
	settings := DefaultSettings()
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	opened := New(filepath.Dir(v.Dir()))
	if _, err := opened.Unlock("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	opened.setAdmin(kitapproval.Admin{})
	settings.KeepUnlocked = true
	if err := opened.SetSettings(settings); !errors.Is(err, ErrKeepUnlockedNeedsPassphrase) {
		t.Fatalf("SetSettings(keep unlocked) without a person = %v, want ErrKeepUnlockedNeedsPassphrase", err)
	}
	if got, _ := opened.Settings(); got.KeepUnlocked {
		t.Fatal("the vault is kept unlocked without a person")
	}
}

// The machine key lies outside the vault directory and the configuration, private to the user, and its
// content is nowhere below the configuration directory.
func TestMachineKeyFileIsPrivateAndOutsideVaultAndConfig(t *testing.T) {
	v, path := keptVault(t)
	configDir := filepath.Dir(v.Dir())
	if rel, err := filepath.Rel(configDir, path); err != nil || !strings.HasPrefix(rel, "..") {
		t.Fatalf("machine key at %s lies below the configuration directory %s", path, configDir)
	}
	key := readKey(t, path)
	_ = filepath.WalkDir(configDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), strings.TrimSpace(string(key))) {
				t.Errorf("%s holds the machine key", p)
			}
		}
		return nil
	})
	if runtime.GOOS == "windows" {
		return
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: mode %v, %v, want %v", p, info.Mode().Perm(), err, want)
		}
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if opened, err := New(configDir).UnlockWithMachineKey(); opened || err == nil {
		t.Fatalf("a machine key others can read: opened %v, %v, want a refusal", opened, err)
	}
}

// The machine key opens the vault only while the sealed setting keeps it unlocked, and never proves a person.
// A machine key put in place while the setting is off opens nothing and is taken away.
func TestMachineKeyOpensOnlyWhileTheSettingSaysSo(t *testing.T) {
	v, path := keptVault(t)
	configDir := filepath.Dir(v.Dir())
	opened := New(configDir)
	if ok, err := opened.UnlockWithMachineKey(); !ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v, want the vault open", ok, err)
	}
	if state, _ := opened.State(); state != StateUnlocked {
		t.Fatalf("state = %v, want unlocked", state)
	}
	if err := opened.Approve([]Scope{wikiScope()}); err == nil {
		t.Fatal("a vault opened with its machine key approved a connection without the passphrase")
	}
	if err := opened.VerifyPassphrase("wrong-phrase"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("VerifyPassphrase(wrong) = %v, want ErrWrongPassphrase", err)
	}
	opened.Forget()

	// Off, with a machine key put back by hand: it opens nothing and goes.
	key := readKey(t, path)
	settings := DefaultSettings()
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	planted, err := v.kv.NewMachineKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeMachineKey(path, planted); err != nil {
		t.Fatal(err)
	}
	locked := New(configDir)
	if ok, err := locked.UnlockWithMachineKey(); ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() while off = %v, %v, want the vault locked", ok, err)
	}
	if state, _ := locked.State(); state != StateLocked {
		t.Fatalf("state = %v, want locked", state)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) || opensWith(t, v.Dir(), planted) || opensWith(t, v.Dir(), key) {
		t.Fatal("the machine key put in place stays usable")
	}
}

// Every way the contract takes a machine key away leaves an earlier copy of it opening nothing: a change of
// passphrase, on a vault locked or unlocked in this process, decrypting, turning the setting off, and a lock
// in a process that holds the vault unlocked. An unlock with the passphrase replaces the key too.
func TestAnEarlierMachineKeyOpensNothing(t *testing.T) {
	steps := map[string]func(t *testing.T, v *Vault){
		"passphrase, unlocked": func(t *testing.T, v *Vault) {
			if err := v.ChangePassphrase("s3cret-phrase", "other-phrase"); err != nil {
				t.Fatal(err)
			}
		},
		"passphrase, locked": func(t *testing.T, v *Vault) {
			if err := New(filepath.Dir(v.Dir())).ChangePassphrase("s3cret-phrase", "other-phrase"); err != nil {
				t.Fatal(err)
			}
		},
		"unlock": func(t *testing.T, v *Vault) {
			if _, err := New(filepath.Dir(v.Dir())).UnlockForVaultProcess("s3cret-phrase"); err != nil {
				t.Fatal(err)
			}
		},
		"off": func(t *testing.T, v *Vault) {
			if err := v.SetSettings(DefaultSettings()); err != nil {
				t.Fatal(err)
			}
		},
		"lock": func(t *testing.T, v *Vault) {
			if err := v.RemoveMachineKey(); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, step := range steps {
		t.Run(name, func(t *testing.T) {
			v, path := keptVault(t)
			earlier := readKey(t, path)
			step(t, v)
			if opensWith(t, v.Dir(), earlier) {
				t.Fatal("the earlier machine key still opens the vault")
			}
			renewed := name == "unlock" || strings.HasPrefix(name, "passphrase")
			if _, err := os.Stat(path); renewed != (err == nil) {
				t.Fatalf("machine key file: %v, want it there %v", err, renewed)
			}
			if renewed && !opensWith(t, v.Dir(), readKey(t, path)) {
				t.Fatal("the new machine key does not open the vault")
			}
		})
	}
}

// A lock in a process that holds the vault locked takes the machine key file away, so the vault stays
// locked for this program until the passphrase is given to unlock it again. An unlock that only proves the
// passphrase, as a managing action does, and a change of passphrase make no machine key; they take the key
// file the lock left in the vault away. The unlock that hands the vault to a vault process makes a new one.
func TestLockingALockedVaultTakesTheMachineKeyAway(t *testing.T) {
	v, path := keptVault(t)
	configDir := filepath.Dir(v.Dir())
	if err := New(configDir).RemoveMachineKey(); err != nil {
		t.Fatal(err)
	}
	if ok, err := New(configDir).UnlockWithMachineKey(); ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() after a lock = %v, %v, want the vault locked", ok, err)
	}
	if err := New(configDir).ChangePassphrase("s3cret-phrase", "other-phrase"); err != nil {
		t.Fatal(err)
	}
	admin := New(configDir)
	if _, err := admin.Unlock("other-phrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) || admin.hasMachineKey() {
		t.Fatalf("a managing unlock after the lock: machine key file %v, key file in the vault %v, want neither",
			err, admin.hasMachineKey())
	}
	if _, err := New(configDir).UnlockForVaultProcess("other-phrase"); err != nil {
		t.Fatal(err)
	}
	if ok, err := New(configDir).UnlockWithMachineKey(); !ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() after the unlock = %v, %v, want the vault open", ok, err)
	}
}

// A vault that never kept itself unlocked has no machine key, and nothing looks for one outside the vault.
func TestNoMachineKeyWithoutTheSetting(t *testing.T) {
	v := tokenVault(t)
	// The home of a test binary is not under the temporary directory here, so a machine key path would fail.
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if err := v.RemoveMachineKey(); err != nil {
		t.Fatalf("RemoveMachineKey() = %v", err)
	}
	if _, err := New(filepath.Dir(v.Dir())).Unlock("s3cret-phrase"); err != nil {
		t.Fatalf("Unlock() = %v", err)
	}
	if ok, err := New(filepath.Dir(v.Dir())).UnlockWithMachineKey(); ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v", ok, err)
	}
}

// A vault opened with its machine key proves no person, so nothing may be deleted on its account.
func TestMachineKeyGivesNoPassphraseProof(t *testing.T) {
	v, _ := keptVault(t)
	opened := New(filepath.Dir(v.Dir()))
	if ok, err := opened.UnlockWithMachineKey(); !ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v", ok, err)
	}
	if opened.TakePassphraseProof() {
		t.Error("a machine key counted as the passphrase")
	}
}
