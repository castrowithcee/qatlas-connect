package vaultproc

import (
	"errors"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

// keptVariables are the variables a vault process takes from the one that starts it: those that place its
// socket, what Windows needs to load system libraries, and the time zone of the log.
var keptVariables = map[string][]string{
	"linux":   {"XDG_RUNTIME_DIR", "TZ"},
	"darwin":  {"XDG_RUNTIME_DIR", "TMPDIR", "TZ"},
	"windows": {"SYSTEMROOT", "TZ"},
}[runtime.GOOS]

// keptPrefix also keeps every variable that starts with it; empty outside a test binary and a test build.
var keptPrefix string

// homeDirectory finds the home directory of the user; only a test build replaces it.
var homeDirectory = systemHome

// systemHome is the home directory in the system's user database. Unlike os.UserHomeDir, and user.Current
// where the database has no entry, it never falls back to the environment.
func systemHome() (string, error) {
	if runtime.GOOS == "windows" {
		u, err := user.Current()
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	u, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

// processEnvironment is the whole environment of a vault process, whoever starts it. A user without a home
// directory in the user database gets none.
func processEnvironment() []string {
	env := []string{} // never nil, which would mean the environment of the starter
	for _, name := range keptVariables {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	if home, err := homeDirectory(); err == nil && home != "" {
		name := "HOME"
		if runtime.GOOS == "windows" {
			name = "USERPROFILE"
		}
		env = append(env, name+"="+home)
	}
	if keptPrefix != "" {
		for _, entry := range os.Environ() {
			if strings.HasPrefix(entry, keptPrefix) {
				env = append(env, entry)
			}
		}
	}
	return env
}

// Prepare is the first step of a vault process, before anything of the program runs: it hardens the process,
// as the kit does again before it takes the handover, and fixes its environment.
func Prepare() error {
	if Supported {
		if err := localipc.Harden(); err != nil {
			return err
		}
	}
	return FixEnvironment()
}

// FixEnvironment reduces the environment of this process to that of a vault process. The process does it
// itself, because an earlier release starts its successor with its own environment.
func FixEnvironment() error {
	env := processEnvironment()
	os.Clearenv()
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		if err := os.Setenv(name, value); err != nil {
			return errors.New("the environment of the vault process cannot be set")
		}
	}
	return nil
}

// KeepEnvironmentForTests lets the vault processes of a test binary keep the variables that start with
// prefix, and the home directory of the test instead of the user's own.
func KeepEnvironmentForTests(prefix string) {
	if !testing.Testing() {
		panic("vaultproc: KeepEnvironmentForTests called outside a test binary")
	}
	keptPrefix, homeDirectory = prefix, os.UserHomeDir
}
