package selftest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// A scratch directory left after a cancel is named, beside the cancel itself.
func TestRunReportsAScratchDirectoryItCannotRemove(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("directory permissions do not stop a removal here")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var locked string
	saved := scenarios
	defer func() { scenarios = saved }()
	scenarios = append(slices.Clone(saved), Scenario{Name: "locked", Run: func(_ context.Context, env *Env) ([]Measurement, error) {
		locked = filepath.Join(env.Dir, "locked")
		if err := os.Mkdir(locked, 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(locked, "file"), nil, 0o600); err != nil {
			return nil, err
		}
		cancel()
		return nil, os.Chmod(locked, 0o500)
	}})
	base := t.TempDir() // before the cleanup below, which therefore runs first
	t.Cleanup(func() {
		if locked != "" {
			_ = os.Chmod(locked, 0o700)
		}
	})

	_, err := Run(ctx, Options{Scenario: "locked", Profile: Smoke(), BaseDir: base})
	var left *RemoveError
	if !errors.As(err, &left) || left.Dir != filepath.Dir(locked) || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled and a RemoveError for %s", err, filepath.Dir(locked))
	}
}
