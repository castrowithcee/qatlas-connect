//go:build linux || darwin

package vaultproc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The vault release v3.10.0 wrote, with kit v0.33.0 and an X25519 key; see the compat fixtures of package vault.
const (
	earlierRelease    = "../vault/testdata/compat/v3.10.0/encrypted"
	earlierPassphrase = "fixture-phrase"
	earlierSecret     = "v-a"
	// formerRelease is the vault release v2.2.0 wrote, under the labels from before the rename.
	formerRelease = "../vault/testdata/compat/v2.2.0/encrypted"
)

// earlierScope is the connection the fixture vault approved for its credential gh-a.
var earlierScope = vault.Scope{Connection: "conn-a", Credential: "gh-a", Provider: "prov-a",
	Origin: "https://a.example", Effects: []string{"read"}, Targets: []string{"o/a"}, Tools: []string{"t.list"}}

// earlierVault is releaseVault of earlierRelease.
func earlierVault(t *testing.T) *testVault {
	t.Helper()
	return releaseVault(t, earlierRelease)
}

// releaseVault copies the vault release into a fresh configuration directory, privately as a vault
// requires, and returns it as a testVault whose key and snapshot are the X25519 ones a vault process of that
// release held, read without an unlock, which would move the vault. That release approved from its document,
// which this one does not read, so the approval is added as it held it.
func releaseVault(t *testing.T, release string) *testVault {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", shortTempDir(t))
	dir := filepath.Join(t.TempDir(), "connect")
	v := vault.New(dir)
	if err := os.MkdirAll(v.Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("version: 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(release)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(release, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v.Dir(), e.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	key := x25519KeyOf(t, v)
	held, err := vault.OpenWithKey(v.Dir(), key)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := held.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	snap.Bindings.Approvals[earlierScope.Connection] = vault.Fingerprint(earlierScope,
		snap.Bindings.IDs[earlierScope.Credential])
	return &testVault{dir: dir, vault: v, key: key, snap: snap, scope: earlierScope}
}

// x25519KeyOf reads the X25519 key of v, which has not moved yet, from its key file with the passphrase.
func x25519KeyOf(t *testing.T, v *vault.Vault) *kitvault.Key {
	t.Helper()
	id, err := age.NewScryptIdentity(earlierPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(v.Dir(), "key.age"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(data), id)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	key, err := kitvault.ParseKey(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// kit033Handover is the state a vault process with kit v0.33.0 hands its successor: the kit's state, whose
// key is the X25519 key's age text.
func kit033Handover(t *testing.T, tv *testVault, locksAt time.Time) []byte {
	t.Helper()
	d := documentOf(tv.snap.Secrets, tv.snap.Bindings)
	doc, err := d.encode()
	d.wipe()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"v": 1, "identity": []byte(tv.key.Text()), "document": doc,
		"unlocked_at": time.Now().Add(-time.Minute), "locks_at": locksAt})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// handedOverFromKit033 has a successor take the vault of earlierVault over from a vault process with kit
// v0.33.0, as an update with a handover does, and returns the vault and the successor's process id once it
// serves the vault with the X25519 key.
func handedOverFromKit033(t *testing.T) (*testVault, int) {
	t.Helper()
	tv := earlierVault(t)
	served := endpointOf(t, tv.vault.Dir())
	predecessor, err := served.Listen()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = predecessor.Close() })
	socket := must(t, served.Path)
	pid := startSuccessor(t, tv, kit033Handover(t, tv, time.Now().Add(time.Hour)))
	moveBeside(t, socket)
	client, ctx := tv.client(t), withTimeout(t)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		status, err := client.Status(ctx)
		if err == nil && status.PID == pid {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Status() after the handover = %+v, %v, want process %d", status, err, pid)
		}
	}
	return tv, pid
}

// unlockMoving unlocks the vault of tv with the passphrase in a fresh value, which moves it to a hybrid key, and
// approves the connection of tv anew.
func unlockMoving(t *testing.T, tv *testVault) *vault.Vault {
	t.Helper()
	v := vault.New(tv.dir)
	if _, err := v.Unlock(earlierPassphrase); err != nil {
		t.Fatal(err)
	}
	if recipient, _ := v.Recipient(); !strings.HasPrefix(recipient, "age1pq1") {
		t.Fatal("the unlock did not move the vault to a hybrid key")
	}
	if err := v.Approve([]vault.Scope{tv.scope}); err != nil {
		t.Fatal(err)
	}
	return v
}

// After an update with a handover from a vault process with kit v0.33.0, the successor holds the X25519 key.
// It serves what the vault on disk holds, which is no approval yet. The next unlock moves the vault to a
// post-quantum key; the successor no longer proves the vault's key, is reached through the earlier recipient and
// locked, and the process started then holds the new key: its status, a call and its lock succeed.
func TestUnlockAfterAKit033HandoverReplacesTheProcess(t *testing.T) {
	tv, pid := handedOverFromKit033(t)
	ctx := withTimeout(t)
	// The vault on disk holds no approval this release reads, so the one handed over counts for nothing.
	wantRefused(t, tv.client(t), tv.scope, vault.ErrApprovalRequired)

	v := unlockMoving(t, tv)
	client, err := ProcessClientOf(v)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Status(ctx); !errors.Is(err, ErrUnproven) {
		t.Fatalf("Status() of the successor after the move = %v, want ErrUnproven", err)
	}
	ended, err := EndEarlierKey(ctx, v)
	if err != nil || ended != pid {
		t.Fatalf("EndEarlierKey() = %d, %v, want the successor %d", ended, err, pid)
	}
	if _, err := client.Status(ctx); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Status() after EndEarlierKey() = %v, want ErrNotRunning", err)
	}
	if again, err := EndEarlierKey(ctx, v); err != nil || again != 0 {
		t.Fatalf("EndEarlierKey() without a process = %d, %v", again, err)
	}
	wantServedWithTheNewKey(t, tv, v)
}

// wantServedWithTheNewKey starts a vault process with what v, moved, holds and fails unless its status, a call
// and its lock succeed, and EndEarlierKey leaves it alone.
func wantServedWithTheNewKey(t *testing.T, tv *testVault, v *vault.Vault) {
	t.Helper()
	ctx := withTimeout(t)
	client, err := ProcessClientOf(v)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(v.Dir(), snap, ServerOptions{Execute: handOut})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	if _, err := client.Status(ctx); err != nil {
		t.Fatalf("Status() of the new process = %v", err)
	}
	if ended, err := EndEarlierKey(ctx, v); err != nil || ended != 0 {
		t.Fatalf("EndEarlierKey() with a process of the new key = %d, %v, want it left alone", ended, err)
	}
	if value, found, err := usedSecret(t, client, "gh-a", "token", tv.scope); err != nil || !found || value != earlierSecret {
		t.Fatalf("the secret of the new process = found %v, %v", found, err)
	}
	if err := client.Lock(ctx); err != nil {
		t.Fatalf("Lock() = %v", err)
	}
}

// A vault process that gets the key without an unlock, as the successor of an update does, takes the settings
// and the agent tokens of a vault under the former labels over before it reads them.
func TestProcessOfAFormerVaultKeepsItsSettingsAndTokens(t *testing.T) {
	tv := releaseVault(t, formerRelease)
	if _, err := vault.ReadSettings(tv.vault.Dir(), tv.key); !errors.Is(err, vault.ErrSettingsUntrusted) {
		t.Fatalf("ReadSettings() before = %v, want ErrSettingsUntrusted", err)
	}
	cfg, err := processConfig(tv.vault.Dir(), tv.key, ServeOptions{ConfigPath: filepath.Join(tv.dir, "config.yaml")})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IdleTimeout != 7*time.Hour || cfg.MaxUnlock != 20*time.Hour {
		t.Errorf("processConfig() = idle %v, maximum %v, want the vault's own", cfg.IdleTimeout, cfg.MaxUnlock)
	}
	held, err := vault.OpenWithKey(tv.vault.Dir(), tv.key)
	if err != nil {
		t.Fatal(err)
	}
	if tokens, err := held.Tokens(); err != nil || len(tokens) != 1 {
		t.Errorf("Tokens() = %d, %v, want the one of the vault", len(tokens), err)
	}
}

// 'qconnect vault lock' reaches a process that still holds the earlier key after the vault moved without the
// unlock replacing it: it cannot prove the vault's key, so it is ended as one that cannot be asked.
func TestLockEndsAProcessOfTheEarlierKey(t *testing.T) {
	tv, pid := handedOverFromKit033(t)
	v := unlockMoving(t, tv)
	locked, err := LockProcess(withTimeout(t), v)
	if err != nil || !locked {
		t.Fatalf("LockProcess() = %v, %v, want the successor %d ended", locked, err, pid)
	}
	if _, err := tv.client(t).Status(withTimeout(t)); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("Status() after the lock = %v, want ErrNotRunning", err)
	}
}
