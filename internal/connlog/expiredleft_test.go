package connlog

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
)

// keepFromRemoval makes the retention fail at path: Windows removes no file that is open, and elsewhere a day
// file that cannot be read is not removed.
func keepFromRemoval(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		return
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
}

// serveVault serves the vault below root from this process, as its vault process would.
func serveVault(t *testing.T, root string) {
	t.Helper()
	runtimeDir, err := os.MkdirTemp("", "cl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	v := vault.New(root)
	unlock(t, v)
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	server, err := vaultproc.NewServer(v.Dir(), snap, vaultproc.ServerOptions{KeepLog: true, RetentionDays: 90})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
}

// An entry whose Append could not remove an expired day file is in the log once, signed, and the caller hears
// of it, whether this process or the vault process wrote it.
func TestAnExpiredFileLeftBehindNeitherLosesNorDoublesTheEntry(t *testing.T) {
	for _, served := range []bool{false, true} {
		root, v := encryptedVault(t)
		if served {
			serveVault(t, root)
		} else {
			unlock(t, v)
		}
		old := oldDay(t, v.Dir(), 100)
		oldDay(t, v.Dir(), 1)
		keepFromRemoval(t, old)

		recorder := &Recorder{Surface: SurfaceCLI,
			Writer: SigningWriter{Logger: invokelog.New(v.Dir(), 0), Vault: v, ProcessSupported: served}}
		err := recorder.Record(configWith(), configWith("wiki"))
		if err == nil || !strings.Contains(err.Error(), "saved and logged, but expired log files could not be removed") {
			t.Errorf("served %v: Record() = %v, want the warning about the files left", served, err)
		}
		if err := recorder.Writer.Append(invokelog.Fields{Path: "cli", Operation: "second.entry", Effect: "read",
			Result: "success"}); !errors.As(err, new(*invokelog.RetentionError)) {
			t.Errorf("served %v: Append() = %v, want a RetentionError", served, err)
		}
		if !exists(old) {
			t.Fatalf("served %v: the expired day file is gone, so nothing was tested", served)
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(old, 0o600)
		}
		for _, operation := range []string{invokelog.OperationConnectionCreate, "second.entry"} {
			var found []string
			for _, line := range logLines(t, v.Dir()) {
				if strings.Contains(line, operation) {
					found = append(found, line)
				}
			}
			if len(found) != 1 || strings.Contains(found[0], `"mac":""`) {
				t.Errorf("served %v: %s is in the log as %q, want one signed entry", served, operation, found)
			}
		}
	}
}
