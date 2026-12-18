package vaultproc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A vault kept unlocked has a vault process without an idle time or a maximum unlock time that ends it.
func TestKeptUnlockedProcessHasNoLimits(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tv := newTestVault(t)
	settings := vault.DefaultSettings()
	settings.IdleTimeout, settings.MaxUnlock, settings.KeepUnlocked = time.Hour, 2*time.Hour, true
	if err := tv.vault.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if idle, maxUnlock, _ := processSettings(tv.vault.Dir(), tv.key); idle < 50*365*24*time.Hour || maxUnlock != 0 {
		t.Fatalf("processSettings() of a vault kept unlocked = %v, %v, want no limit", idle, maxUnlock)
	}
}

// A call that finds no vault process opens nothing where the vault has no machine key: it reports the vault
// locked as before, and the vault stays locked.
func TestOpeningClientLeavesAVaultWithoutMachineKeyLocked(t *testing.T) {
	tv := newTestVault(t)
	configPath := filepath.Join(tv.dir, "config.yaml")
	client := tv.client(t).OpeningWithMachineKey(configPath)
	if err := client.Check(context.Background(), tv.scope); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Check() = %v, want ErrNotRunning", err)
	}
	if opened, err := OpenWithMachineKey(context.Background(), configPath, client); opened || err != nil {
		t.Fatalf("OpenWithMachineKey() = %v, %v, want nothing opened", opened, err)
	}
	if state, _ := vault.New(tv.dir).State(); state != vault.StateLocked {
		t.Fatalf("state = %v, want locked", state)
	}
	// Status and Lock never open the vault.
	if _, err := client.Status(context.Background()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Status() = %v, want ErrNotRunning", err)
	}
}
