package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Linking the command under test takes seconds, and most tests run the same program, so each set of build
// flags is built once per test run, below buildsDir, which TestMain removes at the end.
var (
	buildsMu  sync.Mutex
	buildsDir string
	builds    = map[string]*sharedBuild{}
)

type sharedBuild struct {
	once sync.Once
	path string
	err  error
}

// sharedProgram builds the command under test with the go build flags given, once per test run, and returns
// the path of the result. No test runs or changes that file: it links or copies it into a directory of its own.
func sharedProgram(t *testing.T, flags ...string) string {
	t.Helper()
	buildsMu.Lock()
	if buildsDir == "" {
		dir, err := os.MkdirTemp("", "qe2e-build")
		if err != nil {
			buildsMu.Unlock()
			t.Fatal(err)
		}
		buildsDir = dir
	}
	key := strings.Join(flags, "\x00")
	b := builds[key]
	if b == nil {
		b = &sharedBuild{}
		builds[key] = b
	}
	root := buildsDir
	buildsMu.Unlock()
	b.once.Do(func() {
		dir, err := os.MkdirTemp(root, "build")
		if err != nil {
			b.err = err
			return
		}
		b.path = filepath.Join(dir, binaryName())
		build := exec.Command("go", append(append([]string{"build"}, flags...), "-o", b.path, ".")...)
		build.Stderr = os.Stderr
		b.err = build.Run()
	})
	if b.err != nil {
		t.Fatalf("building the binary: %v", b.err)
	}
	return b.path
}

// removeSharedPrograms removes what sharedProgram built.
func removeSharedPrograms() {
	if buildsDir != "" {
		_ = os.RemoveAll(buildsDir)
	}
}

// copyProgram writes a copy of the program src to dst, for a test that renames, replaces or updates it.
func copyProgram(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// acceptanceInParallel skips a short run for the reason given and runs the test beside the other parallel
// ones. Only a test with its own home, runtime directory, configuration and mock servers may call it: one that
// sets no variable of this process and neither ends processes it did not start nor changes its program.
func acceptanceInParallel(t *testing.T, reason string) {
	t.Helper()
	if testing.Short() {
		t.Skip(reason)
	}
	t.Parallel()
}
