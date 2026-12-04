package scripts

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runTestRun runs scripts/test-run in a synthetic environment: its own home, config and lock directories,
// and none of the variables it manages. It returns what the wrapped command saw and the wrapper's stderr.
func runTestRun(t *testing.T, budget string, extra ...string) (seen, stderr string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not installed")
	}
	root := t.TempDir()
	home, config, runtime, locks := filepath.Join(root, "home"), filepath.Join(root, "config"), filepath.Join(root, "run"), filepath.Join(root, "locks")
	for _, d := range []string{home, config, runtime} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if budget != "" {
		if err := os.WriteFile(filepath.Join(config, "test-budget.env"), []byte(budget), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "TEST_") || strings.HasPrefix(k, "XDG_") || strings.HasSuffix(strings.ToLower(k), "_proxy") {
			continue
		}
		switch k {
		case "GOMAXPROCS", "GOPROXY", "GOTOOLCHAIN", "TZ", "HOME":
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "HOME="+home, "XDG_CONFIG_HOME="+config, "XDG_RUNTIME_DIR="+runtime, "TEST_LOCK_DIR="+locks)
	env = append(env, extra...)

	cmd := exec.Command(sh, "test-run", "sh", "-c",
		`echo "$GOMAXPROCS|$GOPROXY|$GOTOOLCHAIN|$TZ|$HTTPS_PROXY|$TEST_CPU|$TEST_MEM"`)
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("test-run: %v\n%s", err, errb.String())
	}
	// The wrapper must leave no lock files outside the directory it was given.
	for _, d := range []string{home, runtime} {
		if entries, _ := os.ReadDir(d); len(entries) > 0 {
			t.Errorf("%s is not empty: %v", d, entries)
		}
	}
	return strings.TrimSpace(out.String()), errb.String()
}

func TestTestRunFallbackValuesAndOffline(t *testing.T) {
	if _, err := os.Stat("/etc/test-budget.env"); err == nil {
		t.Skip("a system-wide budget file is present")
	}
	seen, stderr := runTestRun(t, "")
	if want := "2|off|local|UTC|http://127.0.0.1:9|200%|2G"; seen != want {
		t.Errorf("wrapped command saw %q, want %q", seen, want)
	}
	if !strings.Contains(stderr, "no host budget") {
		t.Errorf("missing fallback notice, stderr: %q", stderr)
	}
}

func TestTestRunBudgetFile(t *testing.T) {
	seen, stderr := runTestRun(t, "TEST_SLOTS=2\nTEST_JOBS=3\nTEST_CPU=150%\nTEST_MEM=1G\n")
	if want := "3|off|local|UTC|http://127.0.0.1:9|150%|1G"; seen != want {
		t.Errorf("wrapped command saw %q, want %q", seen, want)
	}
	if strings.Contains(stderr, "no host budget") {
		t.Errorf("unexpected fallback notice: %q", stderr)
	}
}

func TestTestRunEnvironmentWinsAndZeroJobsKeepsParallelism(t *testing.T) {
	seen, _ := runTestRun(t, "TEST_JOBS=3\n", "TEST_JOBS=0", "TEST_TIMEOUT=0")
	if !strings.HasPrefix(seen, "|off|") {
		t.Errorf("GOMAXPROCS must stay unset with TEST_JOBS=0, saw %q", seen)
	}
}
