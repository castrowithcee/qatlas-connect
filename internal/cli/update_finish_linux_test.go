package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rollback whose program is replaced but whose later step fails ends with success and the notice once, with
// what to do next.
func TestRollbackReportsAFailedLaterStepOnce(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores a read-only directory")
	}
	withChosenProgram(t, "#!/bin/sh\n[ \"$1\" = transition ] && chmod 555 \"$(dirname \"$0\")\"\nexit 0\n")
	withInteractive(t, false)
	f := newRollbackFixture(t, readableConfig, nil)
	bin := filepath.Dir(f.executable)
	t.Cleanup(func() { _ = os.Chmod(bin, 0o755) })
	if err := os.WriteFile(filepath.Join(bin, "qatlas"), []byte("old-program"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, stderr, program := f.run(t, nil, "--yes", "--confirm")
	if code != exitOK || program == "old-program" {
		t.Fatalf("exit code = %d, stderr = %q, program %q", code, stderr, program)
	}
	if n := strings.Count(stderr, "is installed, but putting the names beside it in order failed"); n != 1 {
		t.Errorf("the notice appears %d times, want once: %q", n, stderr)
	}
	if !strings.Contains(stderr, "Fix the cause") {
		t.Errorf("stderr names no next step: %q", stderr)
	}
}
