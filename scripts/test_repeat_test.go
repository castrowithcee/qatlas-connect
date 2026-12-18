package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestTestRepeat runs scripts/test-repeat with a changedtests that prints list and a go that logs its
// arguments and fails for the package ./bad.
func TestTestRepeat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("CI repeats tests on ubuntu only")
	}
	for _, tc := range []struct {
		name, list, calls string
		fails             bool
	}{
		{name: "nothing changed"},
		{
			name:  "each package",
			list:  ".\tTestA\n./b\tTestB|TestC\n",
			calls: "test -count=5 -timeout 15m -run ^(TestA)$ .\ntest -count=5 -timeout 15m -run ^(TestB|TestC)$ ./b\n",
		},
		{
			name:  "failure before the last package",
			list:  "./bad\tTestA\n./b\tTestB\n",
			calls: "test -count=5 -timeout 15m -run ^(TestA)$ ./bad\n",
			fails: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "calls")
			for name, body := range map[string]string{
				"changedtests": `[ "$1" = base ] && printf '%s' "$LIST"`,
				"go":           `echo "$*" >>"$CALLS"; case "$*" in *" ./bad") exit 1 ;; esac`,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("./test-repeat", "base", "5")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "LIST="+tc.list, "CALLS="+log)
			out, err := cmd.CombinedOutput()
			if (err != nil) != tc.fails {
				t.Errorf("error %v, want failure %v\n%s", err, tc.fails, out)
			}
			calls, _ := os.ReadFile(log)
			if string(calls) != tc.calls {
				t.Errorf("go calls:\n%swant:\n%s", calls, tc.calls)
			}
		})
	}
}
