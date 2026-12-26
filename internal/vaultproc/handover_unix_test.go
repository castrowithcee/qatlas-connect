//go:build linux || darwin

package vaultproc

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-connect/internal/release"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// writeRelease writes a release whose archive holds program as bin/qconnect, signed by signer.
func writeRelease(t *testing.T, program []byte, signer ssh.Signer) ReleaseFiles {
	t.Helper()
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "bin/" + programName, Mode: 0o755, Size: int64(len(program)),
		Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(program)
	_ = tw.Close()
	_ = gz.Close()
	const name = "qconnect_v9.9.9_linux_amd64.tar.gz"
	sum := sha256.Sum256(archive.Bytes())
	checksums := []byte(hex.EncodeToString(sum[:]) + "  " + name + "\n")
	dir := t.TempDir()
	files := ReleaseFiles{Checksums: filepath.Join(dir, "checksums.txt"),
		Signature: filepath.Join(dir, release.SignatureAsset), Archive: filepath.Join(dir, name), ArchiveName: name}
	for path, content := range map[string][]byte{files.Checksums: checksums, files.Archive: archive.Bytes(),
		files.Signature: releasetest.Sign(t, signer, release.Namespace, "sha256", checksums)} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// programLimit is the size in bytes at which the workflow file fails the build of a release program.
func programLimit(t *testing.T, workflow string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", workflow))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^ +LIMIT_MIB: ([0-9]+)$`).FindSubmatch(data)
	if found == nil {
		t.Fatalf("%s has no LIMIT_MIB", workflow)
	}
	mib, err := strconv.Atoi(string(found[1]))
	if err != nil {
		t.Fatal(err)
	}
	return mib << 20
}

// The process takes a file as large as the CI lets a release program grow, so an update never locks the vault
// because of a program's size. One limit applies to the archive and the program; the archive here is empty
// space of that size, which gets past the limit and then fails to verify.
func TestHandoverLimitIsNotBelowTheProgramLimitOfTheCI(t *testing.T) {
	size := max(programLimit(t, "ci.yml"), programLimit(t, "final-check.yml"))
	trusted := releasetest.NewSigner(t)
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{TrustedKeys: []ssh.PublicKey{trusted.PublicKey()},
		ConfigPath: filepath.Join(tv.dir, "config.yaml"), Version: "v9.9.9"})
	files := writeRelease(t, []byte("synthetic program"), trusted)
	if err := os.Truncate(files.Archive, int64(size)); err != nil {
		t.Fatal(err)
	}
	_, _, err := client.PrepareHandover(withTimeout(t), files)
	var refused *kitvaultproc.HandoverError
	if !errors.As(err, &refused) || refused.Reason != kitvaultproc.HandoverNotVerified {
		t.Fatalf("PrepareHandover() with an archive of %d bytes = %v (%+v), want one read and not verified", size, err, refused)
	}
}

// A second handover is refused while the first one is under way, as ErrHandoverBusy and never as
// ErrHandover, which says that the process locked itself: it goes on serving.
func TestASecondHandoverIsBusyAndLocksNothing(t *testing.T) {
	trusted := releasetest.NewSigner(t)
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{TrustedKeys: []ssh.PublicKey{trusted.PublicKey()},
		ConfigPath: filepath.Join(tv.dir, "config.yaml"), Version: "v9.9.9"})
	ctx := withTimeout(t)
	files := writeRelease(t, []byte("synthetic program"), trusted)
	_, first, err := client.PrepareHandover(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, second, err := client.PrepareHandover(ctx, files); second != nil || !errors.Is(err, ErrHandoverBusy) || errors.Is(err, ErrHandover) {
		t.Fatalf("the second PrepareHandover() = %v, %v, want ErrHandoverBusy alone", second, err)
	}
	if _, err := client.Status(ctx); err != nil {
		t.Fatalf("Status() after the refused handover = %v, want an unlocked process", err)
	}
}

// A handover the process refuses over a real request, a release that does not verify at the prepare or a
// program that was not replaced at the commit, locks the process, is told with Connect's reason, and is
// logged as before the kit, as one signed entry.
func TestRefusedHandoversAreLoggedAsBefore(t *testing.T) {
	trusted := releasetest.NewSigner(t)
	for name, tc := range map[string]struct {
		signer ssh.Signer
		commit bool
		reason string
		logged string
	}{
		"a release that does not verify": {releasetest.NewSigner(t), false, "it could not verify the release",
			"release-unverified"},
		"a program that was not replaced": {trusted, true, "its program was not replaced", "program-unchanged"},
	} {
		t.Run(name, func(t *testing.T) {
			tv := newTestVault(t)
			server, client := tv.serve(t, ServerOptions{KeepLog: true, RetentionDays: 90,
				TrustedKeys: []ssh.PublicKey{trusted.PublicKey()}, ConfigPath: filepath.Join(tv.dir, "config.yaml"),
				Version: "v9.9.9"})
			ctx := withTimeout(t)
			behaviour, handover, err := client.PrepareHandover(ctx, writeRelease(t, []byte("synthetic program"), tc.signer))
			if tc.commit {
				if err != nil || behaviour != vault.UpdateHandover || handover == nil {
					t.Fatalf("PrepareHandover() = %q, %v, %v, want a handover to commit", behaviour, handover, err)
				}
				_, err = handover.Commit(ctx)
			}
			if !errors.Is(err, ErrHandover) || !strings.Contains(err.Error(), ErrHandover.Error()+": "+tc.reason) {
				t.Fatalf("the handover = %v, want ErrHandover: %s", err, tc.reason)
			}
			select {
			case <-server.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the process still serves after the refused handover")
			}
			if got, want := handoverLog(t, tv.vault.Dir()), []string{tc.logged}; !slices.Equal(got, want) {
				t.Fatalf("the handover entries = %q, want %q", got, want)
			}
		})
	}
}

// The vault is handed over only to a release at least as new as the running program; writeRelease's is
// v9.9.9. A program without a release version hands over to none.
func TestHandoverOnlyGoesToAReleaseNotOlder(t *testing.T) {
	trusted := releasetest.NewSigner(t)
	for running, refusedFor := range map[string]kitvaultproc.HandoverReason{
		"v9.9.9":       "",
		"v9.9.8":       "",
		"v9.9.9-rc.1":  "",
		"v9.9.10-rc.1": kitvaultproc.HandoverOlder,
		"v10.0.0":      kitvaultproc.HandoverOlder,
		"dev":          kitvaultproc.HandoverNotVerified,
	} {
		t.Run(running, func(t *testing.T) {
			tv := newTestVault(t)
			server, client := tv.serve(t, ServerOptions{TrustedKeys: []ssh.PublicKey{trusted.PublicKey()},
				ConfigPath: filepath.Join(tv.dir, "config.yaml"), Version: running})
			_, handover, err := client.PrepareHandover(withTimeout(t),
				writeRelease(t, []byte("synthetic program"), trusted))
			if handover != nil {
				defer handover.Close()
			}
			if refusedFor == "" {
				if err != nil || handover == nil {
					t.Fatalf("PrepareHandover() = %v, %v, want a handover", handover, err)
				}
				return
			}
			var refused *kitvaultproc.HandoverError
			if !errors.As(err, &refused) || refused.Reason != refusedFor || !errors.Is(err, ErrHandover) {
				t.Fatalf("PrepareHandover() = %v, want ErrHandover for %q", err, refusedFor)
			}
			select {
			case <-server.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("the process still serves after the refused handover")
			}
		})
	}
}
