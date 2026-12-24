//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	qconfig "github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider/bookstack"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// TestUpdateHandsTheVaultOverToTheNewProgram updates real binaries against a local signed test release while
// an MCP server runs on an unlocked vault. With the setting handover the vault stays unlocked: the server's
// next call reads the vault credential, the vault process is a new one, and the log records the handover.
// With the setting lock the same update locks the vault, and the call reports vault-locked.
//
// The case from the earlier release starts from a program built with the tag legacy_vault_names, which
// reaches its vault process by the names of the release before qatlas-connect: its proof label, its runtime
// directory. Its vault process hands over to this release's program all the same, which then serves this
// release's socket alone; before the update, this release's program does not reach the earlier process.
//
// The case from a release before the kit's channel starts from a program built out of the source of
// kitlessTag, whose vault process speaks Connect's own protocol and hands its successor the earlier format,
// which this release's successor reads. The case from unaskedTag starts from the last program that sends the
// handover without being asked.
func TestUpdateHandsTheVaultOverToTheNewProgram(t *testing.T) {
	if testing.Short() {
		t.Skip("the acceptance run builds the binary six times")
	}
	signer := releasetest.NewSigner(t)
	rel := handoverRelease{signer, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))),
		selfupdatetest.NewServer(t)}
	for _, tc := range []struct {
		name      string
		behaviour vault.UpdateBehaviour
		earlier   bool
		fromTag   string
	}{
		{string(vault.UpdateHandover), vault.UpdateHandover, false, ""},
		{string(vault.UpdateLock), vault.UpdateLock, false, ""},
		{"handover from the earlier release", vault.UpdateHandover, true, ""},
		{"handover from a release before the kit's channel", vault.UpdateHandover, false, kitlessTag},
		{"handover from a release that sends it unasked", vault.UpdateHandover, false, unaskedTag},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updateHandoverCase(t, rel, tc.behaviour, tc.earlier, tc.fromTag)
		})
	}
}

// handoverRelease is the local release server with its signer, one for all cases, so that the cases' programs
// built with the same version and tags are the same program and are built once.
type handoverRelease struct {
	signer   ssh.Signer
	keyLine  string
	releases *selfupdatetest.Server
}

// kitlessTag is the last release after the rename whose vault process speaks Connect's own protocol and
// hands its successor the earlier format; the successor of this release takes the vault over from it.
const kitlessTag = "v3.6.0"

// unaskedTag is the last release whose vault process sends the handover through a pipe right after the start,
// before its successor asks for it.
const unaskedTag = "v3.11.0"

// updateHandoverCase runs one case; fromTag builds the program the update starts from out of the source of
// that release instead of this one.
func updateHandoverCase(t *testing.T, rel handoverRelease, behaviour vault.UpdateBehaviour, earlier bool,
	fromTag string) {
	const (
		storedID     = "canary-handover-id-5d27a1"
		storedSecret = "canary-handover-secret-93be60"
		passphrase   = "canary-passphrase-handover-8c41"
	)
	dir := t.TempDir()
	bin := filepath.Join(dir, "prefix", "bin", "qconnect")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	wiki := mock(t, "Token "+storedID+":"+storedSecret, []map[string]any{page(1, "Handover Runbook")}, "<p>x</p>")

	// The local release server: a signed v3.1.0 whose program is built below.
	signer, releases := rel.signer, rel.releases
	build := func(path, version, tags, src string) { buildHandoverProgram(t, rel, path, version, tags, src) }
	tags := "e2e"
	if earlier {
		tags += ",legacy_vault_names"
	}
	src := ""
	if fromTag != "" {
		src = taggedSource(t, fromTag)
	}
	build(bin, "v3.0.0", tags, src)
	next := filepath.Join(dir, "next")
	build(next, "v3.1.0", "e2e", "")
	program, err := os.ReadFile(next)
	if err != nil {
		t.Fatal(err)
	}
	releases.Set(selfupdatetest.Program(t, signer, "v3.1.0", "linux", runtime.GOARCH, program))

	configPath := filepath.Join(dir, "config.yaml")
	config := fmt.Sprintf(`version: 4
services:
  wiki:
    provider: bookstack
    base_url: %s
%scredentials:
  vault-reader:
    type: vault
connections:
  wiki:
    service: wiki
    credential: vault-reader
defaults:
  connections:
    bookstack: wiki
`, wiki.URL, handoverCertificates(t, fromTag))
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	v := vault.New(dir)
	if fromTag == "" {
		seedVault(t, v, configPath, storedID, storedSecret, passphrase)
	}
	if behaviour != vault.UpdateHandover {
		if _, err := v.Unlock(passphrase); err != nil {
			t.Fatal(err)
		}
		if err := v.SetUpdateBehaviour(behaviour); err != nil {
			t.Fatal(err)
		}
	}
	runtimeDir, err := os.MkdirTemp("", "qv")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })

	var seen strings.Builder
	env := []string{
		"HOME=" + dir,
		"PATH=" + os.Getenv("PATH"),
		"XDG_RUNTIME_DIR=" + runtimeDir,
		secret.StoreSelector + "=none",
		"QCONNECT_CONFIG=" + configPath,
	}
	c := &runner{bin: bin, seen: &seen, env: env}
	if fromTag != "" {
		// This release's vault has a key no earlier release reads, so the program of the tag sets up its own.
		seedVaultWith(t, c, storedID, storedSecret, passphrase)
	}
	var vaultPIDs []int
	t.Cleanup(func() {
		_, _, _ = c.run(t, "vault", "lock")
		for _, pid := range vaultPIDs {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			unregisterVaultProcess(pid)
		}
	})
	statusPID := func() int {
		t.Helper()
		code, stdout, stderr := c.run(t, "vault", "status", "--output", "json")
		var doc struct {
			PID int64 `json:"pid"`
		}
		if code != 0 || json.Unmarshal([]byte(stdout), &doc) != nil {
			t.Fatalf("vault status: exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
		return int(doc.PID)
	}

	out, code := runAtTerminal(t, c, passphrase+"\n", "vault", "unlock")
	oldPID, ok := unlockedVaultPID(out, bin)
	if code != 0 || !ok {
		t.Fatalf("unlock: exit %d, output %q", code, out)
	}
	vaultPIDs = append(vaultPIDs, oldPID)
	sockets := func(name string) []string {
		found, _ := filepath.Glob(filepath.Join(runtimeDir, name, "vault-*"))
		return found
	}
	if earlier {
		if len(sockets("qatlas")) == 0 || len(sockets("qatlas-connect")) != 0 {
			t.Fatalf("the earlier program's vault process listens at %v and %v, want the earlier runtime directory only",
				sockets("qatlas"), sockets("qatlas-connect"))
		}
	}
	if earlier {
		nextRunner := &runner{bin: next, seen: &seen, env: c.env}
		if code, stdout, stderr := nextRunner.run(t, "vault", "status", "--output", "json"); code != 0 ||
			!strings.Contains(stdout, `"process":"none"`) {
			t.Fatalf("vault status of the new program before the update: exit %d, stdout %q, stderr %q, want no "+
				"vault process", code, stdout, stderr)
		}
	}

	broker := startBroker(t, c)
	pages := `{"operation":"bookstack.pages.list","connection":"wiki"}`
	if call := broker.call(t, pages, "invoke"); call.Result.IsError ||
		!strings.Contains(string(call.Result.Structured), "Handover Runbook") {
		t.Fatalf("call before the update = %+v", call.Result)
	}
	mcpPID := broker.cmd.Process.Pid
	code, stdout, stderr := c.run(t, "update", "--yes", "--confirm", "--output", "json")
	if code != 0 || !strings.Contains(stdout, `"updated":true`) || !strings.Contains(stdout, `"signed":true`) {
		t.Fatalf("update: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if got, _ := os.ReadFile(bin); !bytes.Equal(got, program) {
		t.Fatal("the installed program is not the release's")
	}

	catchUpCertificates(t, c, configPath, passphrase, fromTag)
	call := broker.call(t, pages, "invoke")
	if exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", mcpPID)); err != nil || exe != bin {
		t.Errorf("MCP server %d runs %q (%v), want the new program at %s", mcpPID, exe, err, bin)
	}
	if _, err := io.WriteString(broker.stdin, `{"jsonrpc":"2.0","id":"discover","method":"server/discover","params":{`+mcpMeta+"}}\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case line := <-broker.lines:
		seen.WriteString(line)
		if !strings.Contains(line, `"version":"v3.1.0"`) {
			t.Errorf("the MCP server does not report version v3.1.0: %s", line)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the MCP server did not answer server/discover")
	}

	switch behaviour {
	case vault.UpdateHandover:
		if !strings.Contains(stderr, "handed over to the new program") || strings.Contains(stderr, "qconnect vault unlock") {
			t.Errorf("update stderr = %q, want the handover and no unlock", stderr)
		}
		if call.Result.IsError || !strings.Contains(string(call.Result.Structured), "Handover Runbook") {
			t.Fatalf("call after the update = %+v, want the page without an unlock", call.Result)
		}
		newPID := statusPID()
		vaultPIDs = append(vaultPIDs, newPID)
		registerVaultProcess(newPID, bin)
		if newPID == oldPID {
			t.Errorf("the vault process is still %d, want a new one", oldPID)
		}
		for deadline := time.Now().Add(5 * time.Second); syscall.Kill(oldPID, 0) == nil && time.Now().Before(deadline); {
			time.Sleep(20 * time.Millisecond)
		}
		if syscall.Kill(oldPID, 0) == nil {
			t.Errorf("the old vault process %d still runs", oldPID)
		}
		if !strings.Contains(readLogs(t, dir), `"operation":"vault.handover"`) {
			t.Error("the log has no vault.handover entry")
		}
		if len(sockets("qatlas-connect")) == 0 || len(sockets("qatlas")) != 0 {
			t.Errorf("after the handover the vault process listens at %v, and %v is left in the earlier runtime "+
				"directory, want this release's socket only", sockets("qatlas-connect"), sockets("qatlas"))
		}
	case vault.UpdateLock:
		if !strings.Contains(stderr, "locked") || !strings.Contains(stderr, "'qconnect vault unlock'") {
			t.Errorf("update stderr = %q, want the lock and the unlock hint", stderr)
		}
		if !call.Result.IsError || !strings.Contains(string(call.Result.Structured), "vault-locked") {
			t.Fatalf("call after the update = %+v, want vault-locked", call.Result)
		}
	}
	for _, canary := range []string{storedID, storedSecret, passphrase} {
		if strings.Contains(seen.String(), canary) {
			t.Errorf("a secret reached the output: %s", canary)
		}
	}
}

// seedVault stores the two secrets of the credential vault-reader in v, encrypts it with passphrase, and
// approves the one connection of the configuration at configPath.
func seedVault(t *testing.T, v *vault.Vault, configPath, storedID, storedSecret, passphrase string) {
	t.Helper()
	offer := func(string) (string, error) { return passphrase, nil }
	for name, value := range map[string]string{"token-id": storedID, "token-secret": storedSecret} {
		if err := v.Set("vault-reader", name, value, offer); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
	reg := capability.NewRegistry()
	if err := bookstack.Register(reg); err != nil {
		t.Fatal(err)
	}
	cfg, err := qconfig.Load(configPath, reg)
	if err != nil {
		t.Fatal(err)
	}
	if approved, _, err := approval.Approve(context.Background(), cfg, v, nil); err != nil || len(approved) != 1 {
		t.Fatalf("approving the connection: %v, %v", approved, err)
	}
}

// seedVaultWith does what seedVault does with the program of r, at a terminal. That program is an earlier
// release, whose prompt for a new vault still offers to leave it unencrypted.
func seedVaultWith(t *testing.T, r *runner, storedID, storedSecret, passphrase string) {
	t.Helper()
	ask := dialogStep{"passphrase: ", passphrase, true}
	for _, step := range []struct {
		stdin   string
		answers []dialogStep
		args    []string
	}{
		{storedID, []dialogStep{{"unencrypted: ", passphrase, true}, {"confirm the passphrase: ", passphrase, true}},
			[]string{"credential", "set", "vault-reader", "token-id"}},
		{storedSecret, []dialogStep{ask}, []string{"credential", "set", "vault-reader", "token-secret"}},
		{"", []dialogStep{ask}, []string{"vault", "approve"}},
	} {
		if out, code := runDialog(t, r, step.stdin, step.answers, step.args...); code != 0 {
			t.Fatalf("%v: exit %d, output %q", step.args, code, out)
		}
	}
}

// buildHandoverProgram builds the program of version with tags from src, this source where empty, set up for
// the local release server of rel. It is stripped like a release build: the updater refuses a program over
// its size limit.
func buildHandoverProgram(t *testing.T, rel handoverRelease, path, version, tags, src string) {
	t.Helper()
	flags := []string{"-tags", tags, "-buildvcs=false", "-trimpath", "-ldflags",
		"-s -w -X github.com/castrowithcee/qatlas-connect/internal/cli.version=" + version +
			" -X 'github.com/castrowithcee/qatlas-connect/internal/release.extraKeyLines=" + rel.keyLine + "'" +
			" -X github.com/castrowithcee/qatlas-connect/internal/selfupdate.testBaseURL=" + rel.releases.RepositoryAPI()}
	if src == "" {
		copyProgram(t, sharedProgram(t, flags...), path)
		return
	}
	cmd := exec.Command("go", append(append([]string{"build"}, flags...), "-o", path, ".")...)
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("building the binary: %v", err)
	}
}

// handoverCertificates is the service's certificate line of a case: none for a program built from
// kitlessTag, which refuses the field; its successor gets it after the update, see catchUpCertificates.
func handoverCertificates(t *testing.T, fromTag string) string {
	if fromTag == kitlessTag {
		return ""
	}
	return mockCertificates(t)
}

// catchUpCertificates gives the successor of a program built from kitlessTag the mocks' certificate.
func catchUpCertificates(t *testing.T, c *runner, path, passphrase, fromTag string) {
	t.Helper()
	if fromTag == kitlessTag {
		approveMockCertificates(t, c, path, passphrase)
	}
}

// approveMockCertificates gives the service wiki of the configuration at path the mocks' certificate and
// approves its connection at a terminal, the way a program from before service certificates is upgraded
// whose vault secret goes to a server the operating system does not trust.
func approveMockCertificates(t *testing.T, c *runner, path, passphrase string) {
	t.Helper()
	reg := capability.NewRegistry()
	if err := bookstack.Register(reg); err != nil {
		t.Fatal(err)
	}
	store := qconfig.NewStore(path, reg)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	certificates, err := os.ReadFile(testCA(t))
	if err != nil {
		t.Fatal(err)
	}
	wiki := cfg.Services["wiki"]
	wiki.CACertificates = string(certificates)
	cfg.Services["wiki"] = wiki
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	// The approval of the earlier release is not read, so the address counts as new.
	answers := []dialogStep{{"passphrase: ", passphrase, true}, {"? [y/N] ", "y", false}}
	if out, code := runDialog(t, c, "", answers, "vault", "approve"); code != 0 ||
		!strings.Contains(out, "approved 1 connection: wiki") {
		t.Fatalf("vault approve with the mocks' certificate: exit %d, output %q", code, out)
	}
}

// readLogs returns the invocation log files of the vault in dir, joined.
func readLogs(t *testing.T, dir string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "vault", "logs", "*.jsonl"))
	var all strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	return all.String()
}
