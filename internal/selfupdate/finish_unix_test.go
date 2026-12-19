//go:build !windows

package selfupdate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
)

// A step after the replacement that fails, here the alias of the former name in a directory the transition
// step made read-only, leaves the update done: the result says so with a notice, and the handover still runs.
func TestFinishFailureAfterTheReplacementIsANotice(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores a read-only directory")
	}
	t.Setenv(transitionLockEnv, "1")
	signer := releasetest.NewSigner(t)
	server := selfupdatetest.NewServer(t, programRelease(t, signer, "v3.1.0"))
	prefix, executable := renamedInstallation(t)
	bin := filepath.Join(prefix, "bin")
	// A former name that is a copy, not yet an alias, is what the step has to replace.
	former := filepath.Join(bin, "qatlas")
	if err := os.Remove(former); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(former, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(bin, 0o755) })
	client := clientFor(server, signer, "v3.0.0", executable)
	var afterRan bool
	client.AfterReplace = func(context.Context, Release) { afterRan = true }
	result, err := client.Update(context.Background())
	if err != nil {
		t.Fatalf("Update() error = %v, want none", err)
	}
	if !result.Updated || !result.Signed || result.Latest != "v3.1.0" {
		t.Errorf("result = %+v, want the installed release", result)
	}
	for _, want := range []string{"v3.1.0 is installed", "alias"} {
		if !strings.Contains(result.Notice, want) {
			t.Errorf("notice %q does not say %q", result.Notice, want)
		}
	}
	if !afterRan {
		t.Error("AfterReplace did not run although the program is replaced")
	}
	assertRegular(t, executable, newBinary)
}
