//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
)

// kitFreeTag is the last release that kept the shared mechanics of the program in its own packages.
const kitFreeTag = "v3.1.0"

const (
	oldInstallID         = "canary-oldinstall-id-71c4e9"
	oldInstallSecret     = "canary-oldinstall-secret-2a0fd5"
	oldInstallPassphrase = "canary-passphrase-oldinstall-b8"
	oldInstallPage       = "Survivor Runbook"
)

// TestAnOldInstallationKeepsWorkingAfterUpdates takes an installation of kitFreeTag with an encrypted vault,
// an approved connection, a signed invocation log and a configuration to olderTag and then to this release.
// Without any migration by the person, the vault then unlocks, the approval still holds, the log verifies and
// the configuration loads.
func TestAnOldInstallationKeepsWorkingAfterUpdates(t *testing.T) {
	if testing.Short() {
		t.Skip("the acceptance run builds three releases")
	}
	in := newOldInstall(t)
	older := filepath.Join(in.dir, "older")
	// olderTag already keeps environment certificates from a vault secret, so it gets the same stand-in.
	olderSource := taggedSource(t, olderTag)
	copyProgram(t, "e2e_trust_linux.go", filepath.Join(olderSource, "e2e_trust_linux.go"))
	buildHandoverProgram(t, in.rel, older, olderTag, "e2e", olderSource)
	buildHandoverProgram(t, in.rel, in.runner.bin, kitFreeTag, "e2e", taggedSource(t, kitFreeTag))
	t.Cleanup(func() { _, _, _ = in.runner.run(t, "vault", "lock") })

	seedVaultWith(t, in.runner, oldInstallID, oldInstallSecret, oldInstallPassphrase)
	in.useUnlocked(t)

	// The updater of kitFreeTag refuses a program of 64 MiB or more, and olderTag is larger. This one step
	// replaces the program the way the installer does: a complete file renamed over the installed one.
	installProgram(t, older, in.runner.bin)
	// This release reads no earlier vault format, so the vault is unlocked once under olderTag.
	in.useUnlocked(t)

	in.updateToCurrent(t)
	in.useUnlocked(t)
	in.verifyAfterTheUpdates(t)
}

// oldInstall is one installation in its own home, with the release server its programs are built for.
type oldInstall struct {
	dir    string
	rel    handoverRelease
	runner *runner
	seen   *strings.Builder
}

func newOldInstall(t *testing.T) *oldInstall {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "prefix", "bin", "qconnect")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	wiki := mock(t, "Token "+oldInstallID+":"+oldInstallSecret, []map[string]any{page(1, oldInstallPage)}, "<p>x</p>")

	configPath := filepath.Join(dir, "config.yaml")
	config := fmt.Sprintf(`version: 4
services:
  wiki:
    provider: bookstack
    base_url: %s
credentials:
  vault-reader:
    type: vault
connections:
  wiki:
    service: wiki
    credential: vault-reader
defaults:
  connections:
    bookstack: wiki
`, wiki.URL)
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	runtimeDir := shortRuntimeDir(t)
	signer := releasetest.NewSigner(t)
	seen := &strings.Builder{}
	in := &oldInstall{dir: dir, seen: seen,
		rel: handoverRelease{signer, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))),
			selfupdatetest.NewServer(t)},
		runner: &runner{bin: bin, seen: seen, env: []string{
			"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "XDG_RUNTIME_DIR=" + runtimeDir,
			secret.StoreSelector + "=none", "QCONNECT_CONFIG=" + configPath,
			// The first release knows no service certificates, and adding them would need a new approval.
			"QATLAS_E2E_OS_CA_FILE=" + testCA(t),
		}}}
	return in
}

// useUnlocked unlocks the vault with the installed program, reads a page with the vault credential and locks
// the vault again.
func (in *oldInstall) useUnlocked(t *testing.T) {
	t.Helper()
	out, code := runAtTerminal(t, in.runner, oldInstallPassphrase+"\n", "vault", "unlock")
	pid, ok := unlockedVaultPID(out, in.runner.bin)
	if code != 0 || !ok {
		t.Fatalf("vault unlock: exit %d, output %q", code, out)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		unregisterVaultProcess(pid)
	})
	code, stdout, stderr := in.runner.run(t, "invoke", "bookstack.pages.list", "--connection", "wiki")
	if code != 0 || !strings.Contains(stdout, oldInstallPage) {
		t.Fatalf("invoke with the vault credential: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	// The log is checked while the vault process holds the key, so every signature is checked too.
	code, stdout, stderr = in.runner.run(t, "vault", "logs", "verify", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"checked"`) {
		t.Fatalf("vault logs verify: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, stderr = in.runner.run(t, "vault", "lock"); code != 0 {
		t.Fatalf("vault lock: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// installProgram replaces the program at path with a copy of src, complete before it takes the name.
func installProgram(t *testing.T, src, path string) {
	t.Helper()
	staged := path + ".new"
	copyProgram(t, src, staged)
	if err := os.Rename(staged, path); err != nil {
		t.Fatal(err)
	}
}

// updateToCurrent publishes this release, signed with the test key, and updates to it.
func (in *oldInstall) updateToCurrent(t *testing.T) {
	t.Helper()
	const current = "v4.0.0"
	next := filepath.Join(in.dir, "next")
	buildHandoverProgram(t, in.rel, next, current, "e2e", "")
	program, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	in.rel.releases.Set(selfupdatetest.Program(t, in.rel.signer, current, "linux", runtime.GOARCH, program))
	code, stdout, stderr := in.runner.run(t, "update", "--yes", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"updated":true`) || !strings.Contains(stdout, `"signed":true`) {
		t.Fatalf("update: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// verifyAfterTheUpdates checks what useUnlocked does not: the configuration loads, the log holds the entries of
// all three releases, and no secret reached any output.
func (in *oldInstall) verifyAfterTheUpdates(t *testing.T) {
	t.Helper()
	if code, stdout, stderr := in.runner.run(t, "config", "validate"); code != 0 {
		t.Errorf("config validate: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	calls := 0
	for _, line := range strings.Split(readLogs(t, in.dir), "\n") {
		var entry struct {
			Operation string `json:"operation"`
		}
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Operation == "bookstack.pages.list" {
			calls++
		}
	}
	if calls != 3 {
		t.Errorf("the log holds %d calls, want one of each release", calls)
	}
	for _, canary := range []string{oldInstallID, oldInstallSecret, oldInstallPassphrase} {
		if strings.Contains(in.seen.String(), canary) {
			t.Errorf("a secret reached the output: %s", canary)
		}
	}
}
