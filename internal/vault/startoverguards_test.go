package vault

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// Storing for a locked vault and unlocking it through one value at once never wait for each other for good.
func TestSetAndUnlockOfOneValueDoNotBlockEachOther(t *testing.T) {
	dir := filepath.Dir(tokenVault(t).Dir())
	for range 40 {
		v := New(dir)
		done := make(chan struct{})
		var calls sync.WaitGroup
		for _, call := range []func() error{
			func() error { return v.Set("wiki", "token", "synthetic-one", nil) },
			func() error { return v.Set("wiki", "other", "synthetic-two", nil) },
			func() error { _, err := v.Unlock("s3cret-phrase"); return err },
		} {
			calls.Go(func() {
				if err := call(); err != nil {
					t.Error(err)
				}
			})
		}
		go func() { calls.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("the calls block each other")
		}
	}
}

// The machine key goes only once the vault moves: a move that fails at its first file leaves a vault it still opens.
func TestAStartOverThatMovesNothingKeepsTheMachineKey(t *testing.T) {
	held, _ := keptVault(t)
	v := New(filepath.Dir(held.Dir()))
	resume := cutShortAt(t, 0)
	if _, err := v.StartOver(nextPhrase, stays); !errors.Is(err, errCutShort) {
		t.Fatalf("StartOver() = %v, want it cut short", err)
	}
	resume()
	if opened, err := New(filepath.Dir(v.Dir())).UnlockWithMachineKey(); err != nil || !opened {
		t.Errorf("UnlockWithMachineKey() = %v, %v, want the vault open", opened, err)
	}
}

// A damaged pending entry stands in the way of no revocation and no setting.
func TestADamagedPendingEntryBlocksNoTokenOrSetting(t *testing.T) {
	v := tokenVault(t)
	createToken(t, v, "agent", "vorbild")
	if err := os.MkdirAll(v.pendingPath(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.pendingPath(), "damaged.age"), []byte("not an age file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := v.RevokeToken("agent"); err != nil {
		t.Errorf("RevokeToken() = %v", err)
	}
	if err := v.SetUpdateBehaviour(UpdateLock); err != nil {
		t.Errorf("SetUpdateBehaviour() = %v", err)
	}
}

// Of two StartOver at once one counts: the other leaves the vault the first made alone, whatever the first found.
func TestTwoStartOverAtOnceMakeOneVault(t *testing.T) {
	for name, interrupted := range map[string]int{"whole vault": -1, "moved in part": 3, "moved": len(earlierNames())} {
		t.Run(name, func(t *testing.T) {
			v, passphrase, _ := lostVault(t)
			want := keyedFiles(t, v.Dir())
			if interrupted == len(earlierNames()) {
				moveOnly(t, v)
			} else if interrupted >= 0 {
				resume := cutShortAt(t, interrupted)
				if _, err := v.StartOver("synthetic-first", stays); !errors.Is(err, errCutShort) {
					t.Fatal(err)
				}
				resume()
			}
			var made map[string]string
			_, err := v.StartOver("synthetic-second", func() error {
				if made != nil {
					t.Error("the second went on although another vault is there")
					return nil
				}
				_, err := New(filepath.Dir(v.Dir())).StartOver(nextPhrase, stays)
				made = keyedFiles(t, v.Dir())
				return err
			})
			if !errors.Is(err, ErrVaultReplaced) {
				t.Fatalf("StartOver() = %v, want ErrVaultReplaced", err)
			}
			if !maps.Equal(keyedFiles(t, v.Dir()), made) {
				t.Error("the vault of the first changed")
			}
			wantEmpty(t, v)
			opensAsLost(t, wantSetAside(t, v, want), passphrase, want)
		})
	}
}

// link moves the file name of v to a directory beside the vault and leaves a link to target(its new path) there.
func link(t *testing.T, v *Vault, name string, target func(path string) string) {
	t.Helper()
	elsewhere := filepath.Join(filepath.Dir(v.Dir()), "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(v.Dir(), name), filepath.Join(elsewhere, name)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target(filepath.Join(elsewhere, name)), filepath.Join(v.Dir(), name)); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

// A relative link keeps the vault where it is, since it would lead nowhere from the directory of its own; an
// absolute one moves and still leads to its file.
func TestLinkedFilesOfTheVault(t *testing.T) {
	for _, name := range []string{keyFile, secretsFile, approvalsFile} {
		v, _, _ := lostVault(t)
		link(t, v, name, func(string) string { return filepath.Join("..", "elsewhere", name) })
		before := keyedFiles(t, v.Dir())
		never := func() error { t.Error("a vault process was ended"); return nil }
		if err := v.CanStartOver(); err == nil {
			t.Errorf("%s: CanStartOver() = nil", name)
		}
		if _, err := v.StartOver(nextPhrase, never); err == nil {
			t.Errorf("%s: StartOver() = nil", name)
		}
		if !maps.Equal(keyedFiles(t, v.Dir()), before) || len(v.EarlierVaults()) != 0 || exists(v.Dir(), earlierPartDir) {
			t.Errorf("%s: a refused StartOver changed the vault", name)
		}
		refusesUntouched(t, besidePlain(t, v))
	}

	v, passphrase, _ := lostVault(t)
	link(t, v, secretsFile, func(path string) string { return path })
	link(t, v, keyFile, func(path string) string { return path })
	want := keyedFiles(t, v.Dir())
	folders, err := v.StartOver(nextPhrase, stays)
	if err != nil || len(folders) != 1 {
		t.Fatalf("StartOver() with absolute links = %v, %v", folders, err)
	}
	wantEmpty(t, v)
	opensAsLost(t, folders[0], passphrase, want)
}
