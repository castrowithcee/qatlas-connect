//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc/vaultproctest"
)

// serveEarlierKey copies the vault release v3.10.0 wrote into the vault of dir and serves it from this test
// process with its X25519 key, as the successor of an update holds it. setup runs between the two, once the
// vault exists.
func serveEarlierKey(t *testing.T, dir string, setup func()) {
	t.Helper()
	v := vault.New(dir)
	key := vaultproctest.CopyEarlierVault(t, v.Dir())
	setup()
	held, err := vault.OpenWithKey(v.Dir(), key)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := held.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
}

// 'vault unlock' of a vault with an X25519 key that a vault process already holds asks for the passphrase
// all the same, since the unlock moves the vault to a post-quantum key; it locks that process, which could
// not prove the new key, and starts one with the new key, which 'vault status' and 'vault lock' reach.
func TestVaultUnlockReplacesTheProcessOfTheEarlierKey(t *testing.T) {
	dir := vaultCredentialFixture(t)
	serveEarlierKey(t, dir, func() { withVaultProcess(t, dir) })
	withVaultPassphrase(t, offeringPassphrase(vaultproctest.EarlierPassphrase))

	code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "unlock", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "unlocked in a vault process (pid ") ||
		!strings.Contains(stderr, "locked the vault process (pid "+strconv.Itoa(os.Getpid())+"), which held the "+
			"vault's key from before it moved to a post-quantum key") {
		t.Fatalf("unlock: exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	recipient, err := vault.New(dir).Recipient()
	if err != nil || !strings.HasPrefix(recipient, "age1pq1") {
		t.Fatalf("Recipient() after the unlock = %v, want a hybrid one", err)
	}
	client, err := vaultproc.ClientFor(vault.New(dir).Dir(), recipient)
	if err != nil {
		t.Fatal(err)
	}
	status, err := client.Status(context.Background())
	if err != nil || status.PID == os.Getpid() {
		t.Fatalf("Status() of the new process = %+v, %v, want another process", status, err)
	}

	withInteractive(t, false)
	code, stdout, _ = runWithInput(t, &Options{}, "", "vault", "status", "--config", configIn(dir), "--output", "json")
	if code != exitOK || !strings.Contains(stdout, `"process":"running"`) || !strings.Contains(stdout, `"pid":`+strconv.Itoa(status.PID)) {
		t.Fatalf("status: exit code = %d, stdout = %q", code, stdout)
	}
	code, stdout, stderr = runWithInput(t, &Options{}, "", "vault", "lock", "--config", configIn(dir))
	if code != exitOK || !strings.Contains(stdout, "the vault is locked") {
		t.Fatalf("lock: exit code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	if _, err := client.Status(context.Background()); !errors.Is(err, vaultproc.ErrNotRunning) {
		t.Fatalf("Status() after the lock = %v, want ErrNotRunning", err)
	}
}
