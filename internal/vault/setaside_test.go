package vault

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault/vaulttest"
)

// earlierVaults are encrypted vaults that a plaintext document of an earlier release may lie beside. Each
// returns its directory, its passphrase and what proves that it was opened.
func earlierVaults() map[string]func(t *testing.T) (*Vault, string, func(t *testing.T, v *Vault)) {
	return map[string]func(t *testing.T) (*Vault, string, func(t *testing.T, v *Vault)){
		"moved to a hybrid key, with entries pending": func(t *testing.T) (*Vault, string, func(*testing.T, *Vault)) {
			v, meta := copyCompat(t, "v3.10.0", "encrypted", false)
			if _, err := v.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			if err := New(filepath.Dir(v.Dir())).Set("queued", "token", "synthetic-queued", nil); err != nil {
				t.Fatal(err)
			}
			return v, meta.Passphrase, func(t *testing.T, v *Vault) {
				wantCompatSecrets(t, v)
				mustValue(t, v, "queued", "token", "synthetic-queued")
			}
		},
		"interrupted move with a bridge": func(t *testing.T) (*Vault, string, func(*testing.T, *Vault)) {
			v, meta := copyCompat(t, "v3.10.0", "encrypted", false)
			blocker := filepath.Join(v.Dir(), previousFile)
			if err := os.MkdirAll(filepath.Join(blocker, "x"), 0o700); err != nil {
				t.Fatal(err)
			}
			if _, err := v.Unlock(meta.Passphrase); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(blocker); err != nil {
				t.Fatal(err)
			}
			return v, meta.Passphrase, wantCompatSecrets
		},
		"kept unlocked by a machine key": func(t *testing.T) (*Vault, string, func(*testing.T, *Vault)) {
			v, _ := keptVault(t)
			return v, "s3cret-phrase", func(t *testing.T, v *Vault) { mustValue(t, v, "gh-a", "token", "synthetic-a") }
		},
	}
}

// besidePlain writes a plaintext document beside the vault v and returns the vault as the next process sees it.
func besidePlain(t *testing.T, v *Vault) *Vault {
	t.Helper()
	other := vaulttest.Unencrypted(t, t.TempDir(),
		vaulttest.Secret{Credential: "wiki-reader", Role: "token", Value: plainCanary},
		vaulttest.Secret{Credential: "crm-key", Role: "token", Value: "synthetic-other"})
	data, err := os.ReadFile(New(other).plainPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v.plainPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return New(filepath.Dir(v.Dir()))
}

// keyedFiles returns every file of dir that belongs to a key, by its path below dir.
func keyedFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range earlierNames() {
		_ = filepath.WalkDir(filepath.Join(dir, name), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(dir, path)
			out[rel] = string(data)
			return nil
		})
	}
	return out
}

// wantSetAside fails unless v has the one directory of an earlier vault, private and holding exactly want.
func wantSetAside(t *testing.T, v *Vault, want map[string]string) string {
	t.Helper()
	dirs := v.EarlierVaults()
	if len(dirs) != 1 {
		t.Fatalf("EarlierVaults() = %v, want one directory", dirs)
	}
	if got := keyedFiles(t, dirs[0]); !maps.Equal(got, want) {
		t.Errorf("%s holds %v, want %v unchanged", dirs[0], slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}
	info, err := os.Stat(dirs[0])
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("Stat() = %v, %v, want mode 0700", info, err)
	}
	if _, err := os.Lstat(filepath.Join(v.Dir(), earlierPartDir)); !os.IsNotExist(err) {
		t.Errorf("%s is left: %v", earlierPartDir, err)
	}
	return dirs[0]
}

// An encrypted vault beside the plaintext document is kept whole in a directory of its own, where its earlier
// passphrase still opens it, and the plaintext document becomes the vault.
func TestEncryptKeepsAnEarlierEncryptedVault(t *testing.T) {
	// The file each kind of vault is there for.
	tellTale := map[string]string{"moved to a hybrid key, with entries pending": previousFile,
		"interrupted move with a bridge": bridgeFile, "kept unlocked by a machine key": machineKeyFile}
	for name, build := range earlierVaults() {
		t.Run(name, func(t *testing.T) {
			old, passphrase, opened := build(t)
			v := besidePlain(t, old)
			want := keyedFiles(t, v.Dir())
			if _, ok := want[tellTale[name]]; !ok || len(want) < 4 {
				t.Fatalf("the earlier vault has no %s: %v", tellTale[name], slices.Sorted(maps.Keys(want)))
			}
			keyPath, keyErr := MachineKeyPath(v.Dir())
			if err := v.Encrypt("new-phrase"); err != nil {
				t.Fatal(err)
			}
			dir := wantSetAside(t, v, want)
			for file, data := range filesOf(t, v.Dir()) {
				if before, ok := want[file]; ok && before == string(data) {
					t.Errorf("%s of the earlier vault is still in place", file)
				}
			}
			again := New(filepath.Dir(v.Dir()))
			if _, err := again.Unlock("new-phrase"); err != nil {
				t.Fatal(err)
			}
			mustValue(t, again, "wiki-reader", "token", plainCanary)
			mustValue(t, again, "crm-key", "token", "synthetic-other")
			if keyErr == nil {
				if _, err := os.Lstat(keyPath); !os.IsNotExist(err) {
					t.Errorf("the machine key of the earlier vault is still there: %v", err)
				}
			}
			earlier := newAt(dir)
			if _, err := earlier.Unlock(passphrase); err != nil {
				t.Fatalf("the earlier vault does not open: %v", err)
			}
			opened(t, earlier)
		})
	}
}

// Any single file an interrupted switch left beside the plaintext document is moved aside, so the new vault
// opens and takes approvals, tokens and settings.
func TestEncryptMovesASingleLeftOverAside(t *testing.T) {
	old, passphrase, _ := earlierVaults()["moved to a hybrid key, with entries pending"](t)
	if _, err := New(filepath.Dir(old.Dir())).Unlock(passphrase); err != nil {
		t.Fatal(err)
	}
	if err := New(filepath.Dir(old.Dir())).Set("queued", "token", "synthetic-queued", nil); err != nil {
		t.Fatal(err)
	}
	pending, err := os.ReadDir(filepath.Join(old.Dir(), pendingDir))
	if err != nil || len(pending) == 0 {
		t.Fatalf("no entry is pending: %v", err)
	}
	left := map[string][]byte{}
	for _, name := range earlierNames() {
		file := name
		if name == pendingDir {
			file = filepath.Join(pendingDir, pending[0].Name())
		}
		data, err := os.ReadFile(filepath.Join(old.Dir(), file))
		if err != nil {
			data = []byte("sealed to an earlier key")
		}
		left[file] = data
	}
	for file, data := range left {
		t.Run(strings.SplitN(filepath.ToSlash(file), "/", 2)[0], func(t *testing.T) {
			v := plainVault(t)
			path := filepath.Join(v.Dir(), file)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := v.Encrypt("phrase"); err != nil {
				t.Fatal(err)
			}
			wantSetAside(t, v, map[string]string{file: string(data)})
			wantEncryptedWhole(t, v, "phrase")
			if _, err := v.CreateToken("agent", []string{"wiki"}, nil); err != nil {
				t.Errorf("CreateToken() = %v", err)
			}
			if err := v.SetUpdateBehaviour(UpdateLock); err != nil {
				t.Errorf("SetUpdateBehaviour() = %v", err)
			}
		})
	}
}

// An Encrypt interrupted after any number of moves is repeated: the earlier vault ends up whole in one
// directory all the same.
func TestInterruptedSetAsideIsFinished(t *testing.T) {
	for moves := range len(earlierNames()) + 1 {
		old, passphrase, opened := earlierVaults()["moved to a hybrid key, with entries pending"](t)
		v := besidePlain(t, old)
		want := keyedFiles(t, v.Dir())
		part := filepath.Join(v.Dir(), earlierPartDir)
		if err := os.Mkdir(part, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, name := range earlierNames()[:moves] {
			if err := os.Rename(filepath.Join(v.Dir(), name), filepath.Join(part, name)); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		if state, err := v.State(); err != nil || state != StateUnencrypted {
			t.Fatalf("%d moves: State() = %v, %v", moves, state, err)
		}
		if err := v.Encrypt("new-phrase"); err != nil {
			t.Fatalf("%d moves: %v", moves, err)
		}
		earlier := newAt(wantSetAside(t, v, want))
		if _, err := earlier.Unlock(passphrase); err != nil {
			t.Fatalf("%d moves: the earlier vault does not open: %v", moves, err)
		}
		opened(t, earlier)
	}
}

// Files of two earlier keys never end up in one directory.
func TestSetAsideKeepsTwoEarlierKeysApart(t *testing.T) {
	v := plainVault(t)
	part := filepath.Join(v.Dir(), earlierPartDir)
	if err := os.Mkdir(part, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{filepath.Join(part, keyFile): "first", filepath.Join(v.Dir(), keyFile): "second"} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.Encrypt("phrase"); err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, dir := range v.EarlierVaults() {
		kept = append(kept, keyedFiles(t, dir)[keyFile])
	}
	slices.Sort(kept)
	if !slices.Equal(kept, []string{"first", "second"}) {
		t.Errorf("kept keys = %v, want both", kept)
	}
	wantEncryptedWhole(t, v, "phrase")
}

// Without files of an earlier key no directory is made, and a plaintext document that cannot be taken over
// leaves an earlier vault beside it where it is.
func TestSetAsideTouchesNothingWithoutNeed(t *testing.T) {
	v := plainVault(t)
	if err := os.Mkdir(filepath.Join(v.Dir(), pendingDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := v.Encrypt("phrase"); err != nil || len(v.EarlierVaults()) != 0 {
		t.Errorf("Encrypt() = %v, EarlierVaults() = %v, want none", err, v.EarlierVaults())
	}

	old, _, _ := earlierVaults()["moved to a hybrid key, with entries pending"](t)
	for _, document := range []string{"{", `{"schema":1,"entries":[]}`} {
		damaged := besidePlain(t, old)
		if err := os.WriteFile(damaged.plainPath(), []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		refusesUntouched(t, damaged)
	}

	linked := besidePlain(t, old)
	if err := os.Symlink(t.TempDir(), filepath.Join(linked.Dir(), earlierPartDir)); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	refusesUntouched(t, linked)
}

// refusesUntouched fails unless Encrypt fails and leaves every file of the earlier key where it is.
func refusesUntouched(t *testing.T, v *Vault) {
	t.Helper()
	want := keyedFiles(t, v.Dir())
	if err := v.Encrypt("phrase"); err == nil {
		t.Fatal("Encrypt() succeeded")
	}
	if got := keyedFiles(t, v.Dir()); !maps.Equal(got, want) || len(v.EarlierVaults()) != 0 {
		t.Error("the earlier vault was moved although nothing took its place")
	}
}
