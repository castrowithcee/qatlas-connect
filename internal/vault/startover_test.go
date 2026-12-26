package vault

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

const nextPhrase = "synthetic-next-phrase"

var errCutShort = errors.New("cut short")

func stays() error { return nil }

// lostVault is an encrypted vault with every file one can have, as the next process sees it, and what opens it.
func lostVault(t *testing.T) (v *Vault, passphrase string, token Token) {
	t.Helper()
	held, _ := keptVault(t)
	approveScopes(t, held, vorbildScope("/work"))
	token = createToken(t, held, "agent", "vorbild")
	if _, err := held.NewRecoveryKey("s3cret-phrase"); err != nil {
		t.Fatal(err)
	}
	v = New(filepath.Dir(held.Dir()))
	if err := v.Set("queued", "token", "synthetic-queued", nil); err != nil {
		t.Fatal(err)
	}
	// The files only a vault with an earlier key has; an unlock takes what it cannot open for no part of the vault.
	for _, name := range []string{bridgeFile, previousFile} {
		if err := os.WriteFile(filepath.Join(v.Dir(), name), []byte("of an earlier key"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return v, "s3cret-phrase", token
}

// opensAsLost fails unless dir holds exactly the files want of lostVault and they still open.
func opensAsLost(t *testing.T, dir, passphrase string, want map[string]string) {
	t.Helper()
	if got := keyedFiles(t, dir); !maps.Equal(got, want) {
		t.Fatalf("%s holds other files than the earlier vault did", dir)
	}
	// The placeholders are no real files of a key, so the vault opens without them.
	for _, name := range []string{bridgeFile, previousFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	earlier := newAt(dir)
	if _, err := earlier.Unlock(passphrase); err != nil {
		t.Fatalf("the earlier vault does not open: %v", err)
	}
	mustValue(t, earlier, "gh-a", "token", "synthetic-a")
	mustValue(t, earlier, "queued", "token", "synthetic-queued")
}

// wantEmpty fails unless the vault beside v opens with nextPhrase and holds nothing of an earlier one.
func wantEmpty(t *testing.T, v *Vault) *Vault {
	t.Helper()
	next := New(filepath.Dir(v.Dir()))
	if opened, err := next.UnlockWithMachineKey(); opened || err != nil {
		t.Fatalf("UnlockWithMachineKey() = %v, %v, want no machine key", opened, err)
	}
	if _, err := next.Unlock(nextPhrase); err != nil {
		t.Fatalf("the new vault does not open: %v", err)
	}
	status, err := next.Status()
	if err != nil || status.Entries != 0 || status.Pending != 0 || status.RecoveryKey {
		t.Errorf("Status() = %+v, %v, want an empty vault", status, err)
	}
	approvals, err := next.Approvals()
	if err != nil || len(approvals) != 0 {
		t.Errorf("Approvals() = %v, %v, want none", approvals, err)
	}
	if tokens, err := next.Tokens(); err != nil || len(tokens) != 0 {
		t.Errorf("%d Tokens(), %v, want none", len(tokens), err)
	}
	if settings, err := next.Settings(); err != nil || settings != DefaultSettings() {
		t.Errorf("Settings() = %+v, %v, want the defaults", settings, err)
	}
	return next
}

// The vault nobody can open is kept whole in a directory of its own, and an empty one takes its place, for which no
// approval, token, setting or machine key of the earlier one counts.
func TestStartOver(t *testing.T) {
	v, passphrase, token := lostVault(t)
	want := keyedFiles(t, v.Dir())
	if len(want) != len(earlierNames()) {
		t.Fatalf("the vault has %d of %d files", len(want), len(earlierNames()))
	}
	keyPath, err := MachineKeyPath(v.Dir())
	if err != nil {
		t.Fatal(err)
	}
	ended := 0
	folders, err := v.StartOver(nextPhrase, func() error {
		ended++
		if !maps.Equal(keyedFiles(t, v.Dir()), want) {
			t.Error("a file moved before the vault process ended")
		}
		return nil
	})
	if err != nil || len(folders) != 1 || ended != 2 {
		t.Fatalf("StartOver() = %v, %v, asked %d times", folders, err, ended)
	}
	if v.PassphraseProven() {
		t.Error("the new passphrase would delete the copies of the earlier vault")
	}
	if _, err := os.Lstat(keyPath); !os.IsNotExist(err) {
		t.Errorf("the machine key is still there: %v", err)
	}
	if dir := wantSetAside(t, v, want); dir != folders[0] {
		t.Errorf("StartOver() names %s, want %s", folders[0], dir)
	}
	next := wantEmpty(t, v)
	if err := next.Set("gh-a", "token", "synthetic-new", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := next.ApproveWithToken(token.Value, []Scope{vorbildScope("/work")}, nil, token.Created); !errors.Is(err, ErrTokenUnknown) {
		t.Errorf("ApproveWithToken() with an earlier token = %v, want ErrTokenUnknown", err)
	}
	opensAsLost(t, folders[0], passphrase, want)
}

// cutShortAt lets n renames through and fails every further one until the returned function runs.
func cutShortAt(t *testing.T, n int) (resume func()) {
	t.Helper()
	original := rename
	t.Cleanup(func() { rename = original })
	rename = func(from, to string) error {
		if n--; n < 0 {
			return errCutShort
		}
		return original(from, to)
	}
	return func() { rename = original }
}

// stillThere fails unless every file of want lies below the vault directory once, byte for byte.
func stillThere(t *testing.T, v *Vault, want map[string]string) {
	t.Helper()
	places := append(v.EarlierVaults(), v.Dir(), v.earlierPart())
	for name, data := range want {
		found := false
		for _, dir := range places {
			found = found || keyedFiles(t, dir)[name] == data
		}
		if !found {
			t.Errorf("%s of the earlier vault is lost", name)
		}
	}
}

// Cut short after any step, the earlier vault is whole, nothing else that makes or fills a vault writes over it or
// mixes with it, and the next StartOver finishes the move.
func TestStartOverCutShortIsFinished(t *testing.T) {
	others := map[string]func(*Vault) error{
		"nothing":      func(*Vault) error { return nil },
		"Create":       func(v *Vault) error { return v.Create("synthetic-other") },
		"Encrypt":      func(v *Vault) error { return v.Encrypt("synthetic-other") },
		"first secret": func(v *Vault) error { return v.Set("wiki", "token", "synthetic-wiki", offering("synthetic-other")) },
		"unlock":       func(v *Vault) error { _, err := v.Unlock("s3cret-phrase"); return err },
	}
	// Every file moves by one rename, and the last names the directory.
	moves := len(earlierNames())
	for step := range moves + 1 {
		for name, other := range others {
			t.Run(fmt.Sprintf("%d %s", step, name), func(t *testing.T) {
				v, passphrase, _ := lostVault(t)
				want := keyedFiles(t, v.Dir())
				resume := cutShortAt(t, step)
				if _, err := v.StartOver(nextPhrase, stays); !errors.Is(err, errCutShort) {
					t.Fatalf("StartOver() = %v, want it cut short", err)
				}
				resume()
				stillThere(t, v, want)
				err := other(New(filepath.Dir(v.Dir())))
				if moved := step > 0 && step < moves; moved && name != "nothing" && err == nil {
					t.Error("a vault moved only in part was taken for one")
				}
				if step == 0 && (name == "unlock" || name == "first secret") {
					return // The vault is in place and takes both.
				}
				stillThere(t, v, want)
				// Only a vault made meanwhile gets a directory of its own.
				most := 1
				if step == moves {
					most = 2
				}
				finishes(t, v, passphrase, want, most)
			})
		}
	}
}

// finishes fails unless StartOver finishes the move of v, with at most most directories afterwards.
func finishes(t *testing.T, v *Vault, passphrase string, want map[string]string, most int) {
	t.Helper()
	folders, err := New(filepath.Dir(v.Dir())).StartOver(nextPhrase, stays)
	if err != nil {
		t.Fatalf("the next StartOver() = %v", err)
	}
	wantEmpty(t, v)
	if _, err := os.Lstat(v.earlierPart()); !os.IsNotExist(err) {
		t.Errorf("%s is left: %v", earlierPartDir, err)
	}
	dirs := v.EarlierVaults()
	if len(dirs) == 0 || len(dirs) > most || len(folders) == 0 {
		t.Errorf("directories %v, of them named now %v, want at most %d", dirs, folders, most)
	}
	for _, dir := range dirs {
		if keyedFiles(t, dir)[keyFile] == want[keyFile] {
			opensAsLost(t, dir, passphrase, want)
			return
		}
	}
	t.Error("no directory holds the earlier vault")
}

// moveOnly leaves the vault as a StartOver cut short between the move and the new vault does.
func moveOnly(t *testing.T, v *Vault) {
	t.Helper()
	if err := v.moveWhen(stays); err != nil {
		t.Fatal(err)
	}
}

// Between the move and the new vault whatever makes a vault finishes the move, also where a new vault was begun.
func TestAMovedVaultIsKeptByWhateverMakesTheNext(t *testing.T) {
	makes := map[string]func(*Vault) error{
		"StartOver": func(v *Vault) error { _, err := v.StartOver(nextPhrase, stays); return err },
		"Create":    func(v *Vault) error { return v.Create(nextPhrase) },
		"Encrypt":   func(v *Vault) error { return v.Encrypt(nextPhrase) },
		"first secret": func(v *Vault) error {
			err := v.Set("wiki", "token", "synthetic-wiki", offering(nextPhrase))
			if err == nil {
				_, err = v.Delete("wiki", "token", nil)
			}
			return err
		},
	}
	for name, make := range makes {
		for _, begun := range [][]string{nil, {recipientFile}, {recipientFile, secretsFile}} {
			t.Run(fmt.Sprintf("%s %v", name, begun), func(t *testing.T) {
				v, passphrase, _ := lostVault(t)
				want := keyedFiles(t, v.Dir())
				moveOnly(t, v)
				other := New(t.TempDir())
				if err := other.Create("synthetic-begun"); err != nil {
					t.Fatal(err)
				}
				for _, file := range begun {
					if err := os.WriteFile(filepath.Join(v.Dir(), file), []byte(keyedFiles(t, other.Dir())[file]), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if missing, err := v.Missing(); err != nil || !missing {
					t.Fatalf("Missing() = %v, %v, want a new vault offered", missing, err)
				}
				if err := make(v); err != nil {
					t.Fatal(err)
				}
				if v.PassphraseProven() {
					t.Error("the new passphrase would delete the copies of the earlier vault")
				}
				wantEmpty(t, v)
				opensAsLost(t, wantSetAside(t, v, want), passphrase, want)
			})
		}
	}
}

// What cannot or must not start over changes nothing.
func TestStartOverRefusals(t *testing.T) {
	v, _, _ := lostVault(t)
	before := keyedFiles(t, v.Dir())
	if _, err := v.StartOver("", stays); !errors.Is(err, ErrEmptyPassphrase) {
		t.Errorf("StartOver(\"\") = %v", err)
	}
	if _, err := v.StartOver(nextPhrase, func() error { return errCutShort }); !errors.Is(err, errCutShort) {
		t.Errorf("StartOver() with a process that keeps running = %v", err)
	}
	if !maps.Equal(before, keyedFiles(t, v.Dir())) || len(v.EarlierVaults()) != 0 {
		t.Error("a refused StartOver changed the vault")
	}

	never := func() error { t.Error("a vault process was ended"); return nil }
	plain := plainVault(t)
	if _, err := plain.StartOver(nextPhrase, never); !errors.Is(err, ErrNoPassphrase) {
		t.Errorf("StartOver() without a passphrase = %v, want ErrNoPassphrase", err)
	}
	if err := plain.Encrypt("phrase"); err != nil {
		t.Fatal(err)
	}
	wantEncryptedWhole(t, plain, "phrase")
	none := New(t.TempDir())
	if _, err := none.StartOver(nextPhrase, never); !errors.Is(err, ErrNothingToStartOver) {
		t.Errorf("StartOver() without a vault = %v, want ErrNothingToStartOver", err)
	}
	if _, err := os.Lstat(none.Dir()); !os.IsNotExist(err) {
		t.Errorf("a vault directory was made: %v", err)
	}
}

// A window that still holds the earlier vault open writes nothing into the new one.
func TestAWindowOnTheEarlierVaultCannotWriteToTheNext(t *testing.T) {
	window, _ := keptVault(t)
	approveScopes(t, window, vorbildScope("/work"))
	if _, err := New(filepath.Dir(window.Dir())).StartOver(nextPhrase, stays); err != nil {
		t.Fatal(err)
	}
	before := keyedFiles(t, window.Dir())
	settings := DefaultSettings()
	settings.RetentionDays = 7
	writes := map[string]func() error{
		"Set":          func() error { return window.Set("gh-a", "token", "synthetic-late", nil) },
		"SetSettings":  func() error { return window.SetSettings(settings) },
		"CreateToken":  func() error { _, err := window.CreateToken("late", []string{"vorbild"}, nil); return err },
		"Approve":      func() error { return window.Approve([]Scope{vorbildScope("/work")}) },
		"recovery key": func() error { _, err := window.NewRecoveryKey(nextPhrase); return err },
		"replacement": func() error {
			_, _, err := window.ReplaceRole("gh-a", "token", "synthetic-a", "synthetic-late")
			return err
		},
	}
	for name, write := range writes {
		if err := write(); err == nil {
			t.Errorf("%s wrote with the key of the earlier vault", name)
		}
	}
	if !maps.Equal(before, keyedFiles(t, window.Dir())) {
		t.Error("the new vault changed")
	}
	wantEmpty(t, window)
	// A window that never opened it stores for the new vault.
	if err := New(filepath.Dir(window.Dir())).Set("gh-a", "token", "synthetic-late", nil); err != nil {
		t.Fatal(err)
	}
	next := New(filepath.Dir(window.Dir()))
	if _, err := next.Unlock(nextPhrase); err != nil {
		t.Fatal(err)
	}
	mustValue(t, next, "gh-a", "token", "synthetic-late")
}

// A vault moved only in part names the command that finishes the move.
func TestAVaultMovedInPartNamesTheWayOn(t *testing.T) {
	v, passphrase, _ := lostVault(t)
	resume := cutShortAt(t, 3)
	if _, err := v.StartOver(nextPhrase, stays); !errors.Is(err, errCutShort) {
		t.Fatal(err)
	}
	resume()
	if _, err := v.Unlock(passphrase); !errors.Is(err, ErrStartOverInterrupted) {
		t.Errorf("Unlock() = %v, want ErrStartOverInterrupted", err)
	}
	if _, err := v.Status(); !errors.Is(err, ErrStartOverInterrupted) {
		t.Errorf("Status() = %v, want ErrStartOverInterrupted", err)
	}
	if err := v.Set("wiki", "token", "synthetic-wiki", nil); !errors.Is(err, ErrStartOverInterrupted) {
		t.Errorf("Set() = %v, want ErrStartOverInterrupted", err)
	}
}
