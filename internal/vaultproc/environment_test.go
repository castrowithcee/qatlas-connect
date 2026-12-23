//go:build linux || darwin || windows

package vaultproc

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/background"
)

// runEnvironmentHelper is the helper process of the modes environ and names (see helperSpec).
func runEnvironmentHelper(spec helperSpec) int {
	if spec.Mode == "environ" {
		keptPrefix, homeDirectory = "", systemHome
		if err := FixEnvironment(); err != nil {
			return 1
		}
		_ = json.NewEncoder(os.Stdout).Encode(os.Environ())
		return 0
	}
	child, ok := background.Inherit()
	if !ok {
		return 2
	}
	child.Fail(strings.Join(variableNames(os.Environ()), " "))
	return 1
}

// variableNames are the sorted names of the variables in env, in upper case as Windows compares them.
func variableNames(env []string) []string {
	var names []string
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		names = append(names, strings.ToUpper(name))
	}
	slices.Sort(names)
	return names
}

// homeVariable names the variable the platform finds the home directory in.
func homeVariable() string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE"
	}
	return "HOME"
}

// setForeignEnvironment sets every kept variable and others a starter could use to steer the process.
func setForeignEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR", "GODEBUG",
		"QCONNECT_CONFIG", "QCONNECT_HOME", "HOME", "USERPROFILE", "ANY_VARIABLE"} {
		t.Setenv(name, filepath.Join(t.TempDir(), "foreign"))
	}
	for _, name := range keptVariables {
		if name != "SYSTEMROOT" {
			t.Setenv(name, "kept-"+name)
		}
	}
}

// Whatever a vault process is started with, it sees only the kept variables, with their values, and the home
// directory of the user database.
func TestFixEnvironmentLeavesOnlyTheFixedVariables(t *testing.T) {
	home, err := systemHome()
	if err != nil || home == "" {
		t.Fatalf("systemHome() = %q, %v", home, err)
	}
	setForeignEnvironment(t)
	if after, err := systemHome(); err != nil || after != home {
		t.Fatalf("systemHome() with a foreign home = %q, %v, want %q", after, err, home)
	}
	want := []string{homeVariable() + "=" + home}
	for _, name := range keptVariables {
		want = append(want, name+"="+os.Getenv(name))
	}
	slices.Sort(want)

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	spec, _ := json.Marshal(helperSpec{Mode: "environ"})
	cmd := exec.Command(program)
	cmd.Env = append(os.Environ(), helperEnv+"="+string(spec))
	out, err := cmd.Output()
	var got []string
	if err != nil || json.Unmarshal(out, &got) != nil {
		t.Fatalf("the helper process = %q, %v", out, err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the environment = %q, want %q", got, want)
	}
}

// StartProcess hands the process it starts only the fixed variables already.
func TestStartProcessPassesOnlyTheFixedVariables(t *testing.T) {
	tv := newTestVault(t)
	client := tv.client(t)
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	setForeignEnvironment(t)
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	spec, _ := json.Marshal(helperSpec{Mode: "names"})
	t.Setenv(helperEnv, string(spec))
	want := append([]string{homeVariable(), helperEnv}, keptVariables...)
	slices.Sort(want)

	_, err := StartProcess(withTimeout(t), tv.dir+"/config.yaml", tv.snap, client)

	if wantErr := "the vault process did not start: " + strings.Join(want, " "); err == nil || err.Error() != wantErr {
		t.Fatalf("StartProcess() = %v, want %q", err, wantErr)
	}
}
