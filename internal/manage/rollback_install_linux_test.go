package manage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/selfupdate"
	"github.com/castrowithcee/qatlas-connect/internal/selfupdate/selfupdatetest"
)

// olderProgram stands in for the older release's program: it rejects a configuration with the version line
// 99, and its transition step makes its own directory read-only, so that the step after the replacement
// fails.
const olderProgram = "#!/bin/sh\n[ \"$1\" = transition ] && chmod 555 \"$(dirname \"$0\")\"\n" +
	"if grep -q '^version: 99' \"$2\"; then exit 1; fi\nexit 0\n"

// rollbackSetup writes the newer configuration with a readable backup and the installed newer program with a
// former name that is a copy, and returns the program's path and a client that serves the older release.
func rollbackSetup(t *testing.T, f *fixture, newer, backup string) (string, *selfupdate.Client) {
	t.Helper()
	dir := filepath.Dir(f.path)
	bin := filepath.Join(t.TempDir(), "bin")
	files := map[string]string{
		f.path: newer,
		filepath.Join(dir, "backups", "config-20260301T100000Z-000.yaml"): backup,
		filepath.Join(bin, "qconnect"):                                    "newer-program",
		// A copy, not yet an alias, is what the step after the replacement has to replace.
		filepath.Join(bin, "qatlas"): "newer-program",
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(bin, 0o755) })
	signer := releasetest.NewSigner(t)
	name, archive := selfupdatetest.Archive(t, "v3.11.0", "linux", "amd64", []byte(olderProgram))
	server := selfupdatetest.NewServer(t, selfupdatetest.Signed(t, signer, "v3.11.0",
		map[string][]byte{name: archive}, selfupdatetest.SignatureOf(t, "v3.11.0")))
	return filepath.Join(bin, "qconnect"), &selfupdate.Client{BaseURL: server.RepositoryAPI(),
		HTTPClient: server.Client(), Version: "v4.0.0", GOARCH: "amd64", Executable: filepath.Join(bin, "qconnect"),
		SigningKeys: []ssh.PublicKey{signer.PublicKey()}}
}

// A rollback whose program is replaced and whose later step fails is done: the restored configuration
// stays, since the older program that is installed reads it and the newer one's configuration it does not.
func TestRollbackKeepsTheRestoredConfigurationWhenALaterStepFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores a read-only directory")
	}
	f := newFixture(t)
	const readable = "version: 4\nmarker: readable\n"
	executable, client := rollbackSetup(t, f, "version: 99\nmarker: newer\n", readable)
	ctx := context.Background()
	target, err := client.Target(ctx, "v3.11.0")
	if err != nil || !target.Older {
		t.Fatalf("Target() = %+v, %v", target, err)
	}
	prepared, err := client.Prepare(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	check, err := f.svc.CheckRollback(ctx, prepared)
	if err != nil || check.Reads || check.Offer == nil {
		t.Fatalf("CheckRollback() = %+v, %v, want an offered backup", check, err)
	}
	result, err := f.svc.Rollback(ctx, client, prepared, check, true)
	if err != nil || !result.Updated || result.Notice == "" {
		t.Fatalf("Rollback() = %+v, %v, want an installed older program with a notice", result, err)
	}
	if got, _ := os.ReadFile(executable); string(got) != olderProgram {
		t.Errorf("program = %q, want the older one", got)
	}
	if got, _ := os.ReadFile(f.path); string(got) != readable {
		t.Errorf("configuration = %q, want the restored backup", got)
	}
}
