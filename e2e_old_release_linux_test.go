//go:build linux

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// oldReleasesRequired is the environment variable that, set to "required", makes a missing tag or module of an
// old release fail the test instead of skipping it. The workflows set it where they load both.
const oldReleasesRequired = "OLD_RELEASES"

// missingOldRelease ends the test: as failed where the old releases are required, as skipped elsewhere.
func missingOldRelease(t testing.TB, format string, args ...any) {
	t.Helper()
	if os.Getenv(oldReleasesRequired) == "required" {
		t.Fatalf(format, args...)
	}
	t.Skipf(format, args...)
}

// taggedSource extracts the source of tag from this repository into a new directory and makes sure that its
// modules are available. Without the tag, as in a shallow checkout, or without its modules, as in an offline
// run that never loaded them, it ends the test as missingOldRelease does.
func taggedSource(t *testing.T, tag string) string {
	t.Helper()
	list, err := os.ReadFile("scripts/old-releases")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Fields(string(list)), tag) {
		t.Fatalf("add %s to scripts/old-releases, CI loads the modules of the releases listed there", tag)
	}
	if _, err := exec.LookPath("git"); err != nil {
		missingOldRelease(t, "git is not installed")
	}
	if err := exec.Command("git", "rev-parse", "--verify", "--quiet", tag+"^{commit}").Run(); err != nil {
		missingOldRelease(t, "the tag %s is not in this checkout, as in a shallow one without tags", tag)
	}
	src := t.TempDir()
	archive := filepath.Join(t.TempDir(), "source.tar")
	if out, err := exec.Command("git", "archive", "--format=tar", "--output="+archive, tag).CombinedOutput(); err != nil {
		t.Fatalf("git archive %s: %v: %s", tag, err, out)
	}
	if out, err := exec.Command("tar", "-xf", archive, "-C", src).CombinedOutput(); err != nil {
		t.Fatalf("extracting %s: %v: %s", tag, err, out)
	}
	download := exec.Command("go", "mod", "download")
	download.Dir = src
	download.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	out, err := download.CombinedOutput()
	if err != nil && bytes.Contains(out, []byte("module lookup disabled")) {
		missingOldRelease(t, "the modules of %s are not available offline", tag)
	}
	if err != nil {
		t.Fatalf("downloading the modules of %s: %v: %s", tag, err, out)
	}
	return src
}

// endRecorder records how missingOldRelease ends a test. Unlike a real test it runs on, so only the first
// entry counts.
type endRecorder struct {
	testing.TB
	ended []string
}

func (*endRecorder) Helper()                 {}
func (r *endRecorder) Fatalf(string, ...any) { r.ended = append(r.ended, "failed") }
func (r *endRecorder) Skipf(string, ...any)  { r.ended = append(r.ended, "skipped") }

func TestMissingOldReleaseFailsWhereRequired(t *testing.T) {
	for value, want := range map[string]string{"": "skipped", "required": "failed"} {
		t.Setenv(oldReleasesRequired, value)
		r := &endRecorder{TB: t}
		missingOldRelease(r, "missing")
		if r.ended[0] != want {
			t.Errorf("%s=%q ends the test as %s, want %s", oldReleasesRequired, value, r.ended[0], want)
		}
	}
}
