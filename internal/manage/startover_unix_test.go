//go:build linux || darwin

package manage

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// The vault process ends before the vault moves; one that does not end keeps the vault where it is.
func TestStartOverEndsTheVaultProcessFirst(t *testing.T) {
	f, client := processFixture(t, false)
	if _, err := client.Status(t.Context()); err != nil {
		t.Fatalf("no vault process runs: %v", err)
	}
	done, err := f.svc.StartOver(t.Context(), nextPassphrase)
	if err != nil || len(done.Folders) != 1 || done.Warning != "" {
		t.Fatalf("StartOver() = %+v, %v", done, err)
	}
	if _, err := client.Status(t.Context()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Errorf("Status() = %v, want no vault process", err)
	}

	f, _ = processFixture(t, true)
	dir := filepath.Dir(f.path)
	before := vaultFiles(t, dir)
	_, err = f.svc.StartOver(t.Context(), nextPassphrase)
	if err == nil || !strings.Contains(err.Error(), "the vault stays where it is") {
		t.Errorf("StartOver() with a process that does not end = %v", err)
	}
	assertUntouched(t, dir, before)
	if folders := vault.New(dir).EarlierVaults(); len(folders) != 0 {
		t.Errorf("the vault was moved to %v", folders)
	}
}

// Where the vault process does not end, the machine key still opens the vault: it may be the last way in.
func TestStartOverKeepsTheMachineKeyWhileTheProcessRuns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	f, _ := processFixture(t, true)
	dir := filepath.Dir(f.path)
	v := vault.New(dir)
	if _, err := v.Unlock("hunter2-phrase"); err != nil {
		t.Fatal(err)
	}
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.StartOver(t.Context(), nextPassphrase); err == nil {
		t.Fatal("StartOver() succeeded beside a process that does not end")
	}
	if opened, err := vault.New(dir).UnlockWithMachineKey(); err != nil || !opened {
		t.Errorf("UnlockWithMachineKey() = %v, %v, want the vault open", opened, err)
	}
}
