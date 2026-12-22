//go:build linux || darwin

package vaultproc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// keptTestVault is newTestVault kept unlocked, with its machine key in a home of the test's own.
func keptTestVault(t *testing.T) *testVault {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tv := newTestVault(t)
	settings := vault.DefaultSettings()
	settings.KeepUnlocked = true
	if err := tv.vault.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	return tv
}

// withStartServing has OpenWithMachineKey serve from this test process instead of starting a program, after
// between ran, which stands for whatever happens while a vault process starts.
func withStartServing(t *testing.T, tv *testVault, between func()) {
	t.Helper()
	original := startProcess
	t.Cleanup(func() { startProcess = original })
	startProcess = func(_ context.Context, _ string, snap vault.Snapshot, _ *Client) (Status, error) {
		between()
		server, err := NewServer(tv.vault.Dir(), snap, ServerOptions{Tokens: true})
		if err != nil {
			return Status{}, err
		}
		t.Cleanup(func() { _ = server.Close() })
		return Status{}, nil
	}
}

// A lock that takes the machine key away while a vault process opened with it starts leaves the vault locked:
// the process is locked again at once. Without such a lock the process stays.
func TestAnOpenThatLosesItsMachineKeyLocksWhatItStarted(t *testing.T) {
	for _, locked := range []bool{false, true} {
		tv := keptTestVault(t)
		withStartServing(t, tv, func() {
			if locked {
				if err := vault.New(tv.dir).RemoveMachineKey(); err != nil {
					t.Error(err)
				}
			}
		})
		client := tv.client(t)
		opened, err := OpenWithMachineKey(context.Background(), filepath.Join(tv.dir, "config.yaml"), client)
		_, statusErr := client.Status(context.Background())
		switch {
		case locked && (opened || err != nil || !errors.Is(statusErr, ErrNotRunning)):
			t.Fatalf("a lock while starting: opened %v, %v, Status() = %v, want the vault locked", opened, err, statusErr)
		case !locked && (!opened || err != nil || statusErr != nil):
			t.Fatalf("no lock: opened %v, %v, Status() = %v, want a vault process", opened, err, statusErr)
		}
		if !locked {
			_ = client.Lock(context.Background())
		}
	}
}

// A lock while the process starts holds also where the caller has given up by then, and where the start reports
// an error although the process is up.
func TestAGivenUpOpenThatLosesItsMachineKeyLocksWhatItStarted(t *testing.T) {
	for _, startFails := range []bool{false, true} {
		tv := keptTestVault(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		withStartServing(t, tv, func() {
			if err := vault.New(tv.dir).RemoveMachineKey(); err != nil {
				t.Error(err)
			}
			cancel()
		})
		if serve := startProcess; startFails {
			startProcess = func(ctx context.Context, path string, snap vault.Snapshot, c *Client) (Status, error) {
				status, err := serve(ctx, path, snap, c)
				return status, errors.Join(err, ctx.Err())
			}
		}
		client := tv.client(t)
		opened, err := OpenWithMachineKey(ctx, filepath.Join(tv.dir, "config.yaml"), client)
		_, statusErr := client.Status(context.Background())
		if opened || errors.Is(err, context.Canceled) != startFails || !errors.Is(statusErr, ErrNotRunning) {
			t.Errorf("start fails %v: opened %v, %v, Status() = %v, want the vault locked",
				startFails, opened, err, statusErr)
		}
	}
}

// A process that does not hand over, as on Windows, reports that the vault is kept unlocked all the same, and
// no update setting.
func TestAProcessWithoutHandoverReportsAVaultKeptUnlocked(t *testing.T) {
	tv := keptTestVault(t)
	withStartServing(t, tv, func() {})
	client := tv.client(t)
	if opened, err := OpenWithMachineKey(context.Background(), filepath.Join(tv.dir, "config.yaml"), client); !opened || err != nil {
		t.Fatalf("opened %v, %v, want a vault process", opened, err)
	}
	status, err := client.Status(context.Background())
	if err != nil || !status.KeepUnlocked || status.Update != "" || status.SettingsUntrusted {
		t.Errorf("Status() = %+v, %v, want kept unlocked without an update setting", status, err)
	}
	_ = client.Lock(context.Background())
}
