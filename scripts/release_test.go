package scripts

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// The names .github/workflows/release.yml hands to the build and the signing.
const (
	releaseNamespace = "qatlas-connect-release"
	releaseSignature = "checksums.txt.qconnect.sig"
)

// buildRelease builds a release of this module from release.json with the kit's releasebuild, for the given
// targets or else all of them, trusting a signing key made for the test. It returns the assets by name.
func buildRelease(t *testing.T, version string, targets ...string) (map[string][]byte, ssh.Signer) {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	config, err := releasebuild.LoadConfig(filepath.Join(root, "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) > 0 {
		config.Targets = targets
	}
	signer := releasetest.NewSigner(t)
	out := filepath.Join(t.TempDir(), "dist")
	var log bytes.Buffer
	names, err := releasebuild.Build(context.Background(), config, releasebuild.Options{
		Dir: root, Program: "qconnect", Namespace: releaseNamespace, SignatureAsset: releaseSignature,
		AllowedSigners: testSigners(t, root, signer),
		ReleasesURL:    "https://github.com/castrowithcee/qatlas-connect/releases",
		Version:        version, Output: out, SourceDate: time.Unix(1700000000, 0), Log: &log,
	})
	if err != nil {
		t.Fatalf("releasebuild: %v\n%s", err, log.String())
	}
	assets := map[string][]byte{}
	for _, name := range names {
		assets[name] = []byte(readFile(t, filepath.Join(out, name)))
	}
	return assets, signer
}

// testSigners writes the allowed signers file of signer and returns its path relative to root, which is how
// releasebuild takes it.
func testSigners(t *testing.T, root string, signer ssh.Signer) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := filepath.Rel(root, dir); err != nil {
		// Windows with the checkout on another drive than the temporary directory.
		if dir, err = os.MkdirTemp(root, ".test-signers-"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
	}
	file := filepath.Join(dir, "allowed-signers")
	line := releaseNamespace + " " + string(ssh.MarshalAuthorizedKey(signer.PublicKey()))
	if err := os.WriteFile(file, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, file)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// archiveFiles returns the regular files of a release archive by their entry name.
func archiveFiles(t *testing.T, name string, raw []byte) map[string][]byte {
	t.Helper()
	if strings.HasSuffix(name, ".zip") {
		return zipFiles(t, raw)
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if files[h.Name], err = io.ReadAll(tr); err != nil {
			t.Fatal(err)
		}
	}
}

func zipFiles(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = body
	}
	return files
}

// TestReleaseBuild builds all five targets from release.json and checks the asset names, the archive contents
// and checksums.txt. No archive under the former program name is published.
func TestReleaseBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds five release targets")
	}
	const tag = "v9.9.9-test.1"
	assets, _ := buildRelease(t, tag)

	want := []string{"checksums.txt", "install.ps1", "install.sh"}
	for _, target := range []string{"linux_amd64.tar.gz", "linux_arm64.tar.gz", "darwin_amd64.tar.gz", "darwin_arm64.tar.gz", "windows_amd64.zip"} {
		name := "qconnect_" + tag + "_" + target
		want = append(want, name)
		checkArchive(t, name, assets[name])
	}
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(assets)); !slices.Equal(got, want) {
		t.Fatalf("assets = %v, want %v", got, want)
	}
	checkChecksums(t, assets)
}

// checkArchive expects the program, the license and, except on Windows, the manual pages, and nothing else.
func checkArchive(t *testing.T, name string, raw []byte) {
	t.Helper()
	files := archiveFiles(t, name, raw)
	windows := strings.HasSuffix(name, ".zip")
	required := []string{"bin/qconnect", "share/doc/qconnect/LICENSE", "share/man/man1/qconnect.1"}
	if windows {
		required = []string{"bin/qconnect.exe", "share/doc/qconnect/LICENSE"}
	}
	for _, file := range required {
		if len(files[file]) == 0 {
			t.Errorf("%s lacks %s", name, file)
		}
	}
	for file := range files {
		page := !windows && strings.HasPrefix(file, "share/man/man1/qconnect") && strings.HasSuffix(file, ".1")
		if !page && !slices.Contains(required, file) {
			t.Errorf("%s contains unexpected %s", name, file)
		}
	}
}

// checkChecksums expects checksums.txt to list every other asset exactly once with its digest.
func checkChecksums(t *testing.T, assets map[string][]byte) {
	t.Helper()
	listed := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(assets["checksums.txt"])), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || listed[fields[1]] {
			t.Fatalf("malformed or repeated checksums line %q", line)
		}
		sum := sha256.Sum256(assets[fields[1]])
		if hex.EncodeToString(sum[:]) != fields[0] {
			t.Errorf("wrong digest for %s", fields[1])
		}
		listed[fields[1]] = true
	}
	if len(listed) != len(assets)-1 {
		t.Errorf("checksums.txt lists %d files, want %d", len(listed), len(assets)-1)
	}
}
