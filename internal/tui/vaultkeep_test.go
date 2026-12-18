package tui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// Where no vault process holds the vault and this window holds no key either, the next check opens the vault
// with its machine key and then finds the vault process it started; a window that holds the key opens nothing.
func TestTheWindowOpensTheVaultWithItsMachineKey(t *testing.T) {
	if !vaultproc.Supported {
		t.Skip("no vault process on this platform")
	}
	for _, unlocked := range []bool{false, true} {
		m, store := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", unlocked)
		var openedFor string
		running := false
		originalOpen, originalStatus := openWithMachineKeyFn, vaultStatusFn
		t.Cleanup(func() { openWithMachineKeyFn, vaultStatusFn = originalOpen, originalStatus })
		openWithMachineKeyFn = func(svc *manage.Service, _ context.Context, _ *vaultproc.Client) bool {
			openedFor, running = svc.Path(), true
			return true
		}
		vaultStatusFn = func(context.Context, *vaultproc.Client) (vaultproc.Status, error) {
			if !running {
				return vaultproc.Status{}, vaultproc.ErrNotRunning
			}
			return vaultproc.Status{PID: 4242}, nil
		}
		msg := m.checkVaultProcess()().(vaultProcessCheckMsg)
		want := store.Path()
		switch {
		case unlocked && (openedFor != "" || !errors.Is(msg.err, vaultproc.ErrNotRunning)):
			t.Fatalf("a window holding the key: opened for %q, check %+v, want nothing opened", openedFor, msg)
		case !unlocked && (openedFor != want || msg.err != nil || msg.status.PID != 4242):
			t.Fatalf("a locked window: opened for %q, check %+v, want %s opened and its vault process found",
				openedFor, msg, want)
		}
	}
}

// Locking in the window takes the machine key away, as 'qconnect vault lock' does.
func TestLockingInTheWindowTakesTheMachineKeyAway(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", true)
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	mustNoError(t, m.secrets.Vault().SetSettings(settings))
	path, err := vault.MachineKeyPath(m.secrets.Vault().Dir())
	mustNoError(t, err)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("no machine key after turning the setting on: %v", err)
	}
	// A call that opens the vault once its vault process is locked finds no machine key.
	reopened := false
	originalEnd := endEarlierFn
	t.Cleanup(func() { endEarlierFn = originalEnd })
	endEarlierFn = func(context.Context, *manage.Service, *vault.Vault) ([]int, error) {
		reopened, _ = vault.New(filepath.Dir(m.secrets.Vault().Dir())).UnlockWithMachineKey()
		return nil, nil
	}
	m.startAdminSession()
	openSectionByName(t, m, sectionServices)
	pump(t, m, "ctrl+l")
	pump(t, m, "y")
	if reopened {
		t.Fatal("the vault opened with its machine key after its vault process was locked")
	}
	if m.fail != "" {
		t.Fatalf("locking reported %q", m.fail)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the machine key file after locking in the window: %v, want it gone", err)
	}
	if ok, err := vault.New(filepath.Dir(m.secrets.Vault().Dir())).UnlockWithMachineKey(); ok || err != nil {
		t.Fatalf("UnlockWithMachineKey() after the lock = %v, %v, want the vault locked", ok, err)
	}
}
