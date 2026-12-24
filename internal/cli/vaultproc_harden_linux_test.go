package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Another program of the same user can never open the handover of a vault process that starts, and the process
// is hardened before it builds the tool registry.
func TestVaultServeKeepsItsHandoverToItself(t *testing.T) {
	dir := encryptedVaultFixture(t, "")
	client := withVaultProcess(t, dir)
	withVaultPassphrase(t, offeringPassphrase("s3cret-phrase"))
	gate := filepath.Join(shortRuntimeDir(t), "gate")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: gate, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_ = l.SetDeadline(time.Now().Add(time.Minute))
	t.Setenv(gateEnv, gate)
	unlocked := make(chan string, 1)
	go func() {
		code, stdout, stderr := runWithInput(t, &Options{}, "", "vault", "unlock", "--config", configIn(dir))
		if code == exitOK {
			unlocked <- ""
			return
		}
		unlocked <- fmt.Sprintf("exit code %d (stdout: %s, stderr: %s)", code, stdout, stderr)
	}()

	for _, place := range []string{"started", "prepared"} {
		conn, err := l.Accept()
		if err != nil {
			t.Fatalf("the vault process did not get to %q: %v", place, err)
		}
		var at string
		var pid int
		if _, err := fmt.Fscan(conn, &at, &pid); err != nil || at != place {
			t.Fatalf("the vault process is at %q, %v, want %q", at, err, place)
		}
		assertHandoverClosed(t, place, pid)
		if _, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid)); place == "prepared" && os.Getuid() != 0 &&
			!errors.Is(err, fs.ErrPermission) {
			t.Errorf("the descriptors of the process before the registry: %v, want them out of reach", err)
		}
		_, _ = conn.Write([]byte{'\n'})
		_ = conn.Close()
	}

	if failed := <-unlocked; failed != "" {
		t.Fatalf("unlock failed: %s", failed)
	}
	if _, err := client.Status(context.Background()); err != nil {
		t.Fatalf("Status() = %v", err)
	}
}

// assertHandoverClosed checks that the handover of process pid is closed to every other process.
func assertHandoverClosed(t *testing.T, place string, pid int) {
	t.Helper()
	for _, fd := range []int{3, 4} {
		for _, flag := range []int{os.O_RDONLY, os.O_WRONLY, os.O_RDWR} {
			f, err := os.OpenFile(fmt.Sprintf("/proc/%d/fd/%d", pid, fd), flag|syscall.O_NONBLOCK, 0)
			if err == nil {
				_ = f.Close()
				t.Errorf("%s: descriptor %d opened with flag %d", place, fd, flag)
			} else if !errors.Is(err, syscall.ENXIO) && !errors.Is(err, fs.ErrPermission) {
				t.Errorf("%s: descriptor %d: %v, want it refused", place, fd, err)
			}
		}
	}
}
