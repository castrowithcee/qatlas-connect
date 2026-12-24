package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

const checksumsText = "0000000000000000000000000000000000000000000000000000000000000001  qconnect_v3.0.0_linux_amd64.tar.gz\n"

// Releases up to LastLegacyVersion, prereleases of it included, are refused; the next one is not.
func TestBeforeRename(t *testing.T) {
	for version, want := range map[string]bool{
		"v0.30.0": true, "v2.1.0": true, "v2.2.0-rc.1": true, LastLegacyVersion: true,
		"v2.2.1-0": false, "v2.2.1": false, "v2.3.0-rc.1": false, "v3.11.0": false,
	} {
		v, err := ParseVersion(version)
		if err != nil {
			t.Fatalf("ParseVersion(%s): %v", version, err)
		}
		if got := BeforeRename(v); got != want {
			t.Errorf("BeforeRename(%s) = %v, want %v", version, got, want)
		}
	}
	for _, tt := range []struct{ got, want string }{
		{ArchiveName("v2.3.0", "linux", "amd64"), "qconnect_v2.3.0_linux_amd64.tar.gz"},
		{ArchiveName("v2.3.0", "windows", "arm64"), "qconnect_v2.3.0_windows_arm64.zip"},
		{ProgramFile("linux"), "bin/qconnect"},
		{ProgramFile("windows"), "bin/qconnect.exe"},
		{ManpageFile, "share/man/man1/qconnect.1"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

// An archive name only stands for a release in its exact form, under the current name and for a version
// after LastLegacyVersion.
func TestParseArchiveName(t *testing.T) {
	version, goos, err := ParseArchiveName("qconnect_v2.3.0_windows_amd64.zip")
	if err != nil || version != "v2.3.0" || goos != "windows" {
		t.Errorf("ParseArchiveName() = %s, %s, %v", version, goos, err)
	}
	for _, name := range []string{
		"qatlas_v2.3.0_linux_amd64.tar.gz", "qatlas_v2.1.0_linux_amd64.tar.gz", "qconnect_v2.1.0_linux_amd64.tar.gz",
		"qconnect_v2.3.0_linux_amd64.zip", "qconnect_v2.3.0_windows_amd64.tar.gz", "qconnect_2.3.0_linux_amd64.tar.gz",
		"qconnect_v2.3.0.tar.gz", "x",
	} {
		if _, _, err := ParseArchiveName(name); err == nil {
			t.Errorf("ParseArchiveName(%s) = nil error", name)
		}
	}
}

// VerifyRelease accepts a signature under Namespace only, not one under the former namespace, however
// validly the trusted key made it.
func TestVerifyReleaseNeedsTheNamespace(t *testing.T) {
	signer := releasetest.NewSigner(t)
	keys := []ssh.PublicKey{signer.PublicKey()}
	data := []byte(checksumsText)
	for namespace, ok := range map[string]bool{Namespace: true, "qatlas-release": false, "file": false} {
		sig := releasetest.Sign(t, signer, namespace, "sha512", data)
		if err := VerifyRelease(data, sig, "qconnect_v3.0.0_linux_amd64.tar.gz", keys); (err == nil) != ok {
			t.Errorf("VerifyRelease() under %s = %v, want ok %v", namespace, err, ok)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	body := []byte(sum + "  a.tar.gz\n" + strings.ToUpper(sum) + " *b.zip\nzz  c.zip\n")
	for name, want := range map[string]string{"a.tar.gz": sum, "b.zip": sum} {
		got, err := ChecksumFor(body, name)
		if err != nil || got != want {
			t.Errorf("ChecksumFor(%s) = %q, %v", name, got, err)
		}
	}
	for _, name := range []string{"c.zip", "missing.zip"} {
		if _, err := ChecksumFor(body, name); err == nil {
			t.Errorf("ChecksumFor(%s) = nil error", name)
		}
	}
}

func TestProgramSHA256(t *testing.T) {
	program := []byte("program bytes")
	sum := sha256.Sum256(program)
	want := hex.EncodeToString(sum[:])

	tarball := func(name string) []byte {
		var tarball bytes.Buffer
		gz := gzip.NewWriter(&tarball)
		tw := tar.NewWriter(gz)
		for name, body := range map[string][]byte{"share/man/man1/" + name + ".1": []byte("man"), "bin/" + name: program} {
			if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
				t.Fatal(err)
			}
			tw.Write(body)
		}
		tw.Close()
		gz.Close()
		return tarball.Bytes()
	}
	zipped := func(name string) []byte {
		var archive bytes.Buffer
		zw := zip.NewWriter(&archive)
		w, _ := zw.Create("bin/" + name + ".exe")
		w.Write(program)
		zw.Close()
		return archive.Bytes()
	}
	for name, archive := range map[string][]byte{
		"qconnect_v3.0.0_linux_amd64.tar.gz": tarball("qconnect"), "qconnect_v3.0.0_windows_amd64.zip": zipped("qconnect"),
	} {
		if got, err := ProgramSHA256(name, archive); err != nil || got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	for name, archive := range map[string][]byte{
		"qconnect_v3.0.0_windows_amd64.zip":  tarball("qconnect"),
		"qconnect_v3.0.0_linux_amd64.tar.gz": zipped("qconnect"),
		// The program has to be under the name of the archive's version.
		"qconnect_v3.0.0_linux_amd64.tar.gz ": tarball("qconnect"),
	} {
		if _, err := ProgramSHA256(name, archive); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ProgramSHA256("qconnect_v3.0.0_linux_amd64.tar.gz", tarball("qatlas")); err == nil {
		t.Error("an archive with the program under the former name accepted")
	}
}

func TestTrustedKeysMatchAllowedSigners(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", ".github", "release-allowed-signers"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "qatlas-release" {
			t.Fatalf("unexpected allowed signers line %q", line)
		}
		want = append(want, fields[1]+" "+fields[2])
	}
	got := trustedKeyLines
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("compiled keys %q differ from .github/release-allowed-signers %q", got, want)
	}
	var wantLines []string
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		wantLines = append(wantLines, line)
	}
	for _, installer := range []struct{ file, prefix, suffix string }{
		{"install.sh", "signer_line='", "'"},
		{"install.ps1", "$signerLine = '", "'"},
	} {
		script, err := os.ReadFile(filepath.Join("..", "..", "scripts", installer.file))
		if err != nil {
			t.Fatal(err)
		}
		var embedded []string
		for _, line := range strings.Split(string(script), "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), installer.prefix); ok {
				embedded = append(embedded, strings.TrimSuffix(rest, installer.suffix))
			}
		}
		if strings.Join(embedded, "\n") != strings.Join(wantLines, "\n") {
			t.Fatalf("scripts/%s embeds %q, want %q from .github/release-allowed-signers", installer.file, embedded, wantLines)
		}
	}
	if len(TrustedKeys()) < len(got) {
		t.Fatal("TrustedKeys() lost a key")
	}
}

// A signature cut short is refused like any other broken one.
func TestVerifyReleaseRefusesATruncatedSignature(t *testing.T) {
	signer := releasetest.NewSigner(t)
	keys := []ssh.PublicKey{signer.PublicKey()}
	data := []byte(checksumsText)
	good := string(releasetest.Sign(t, signer, Namespace, "sha512", data))
	for name, sig := range map[string]string{
		"magic only": "-----BEGIN SSH SIGNATURE-----\nU1NIU0lH\n-----END SSH SIGNATURE-----\n",
		"truncated":  strings.Join(strings.SplitN(good, "\n", 3)[:2], "\n") + "\n-----END SSH SIGNATURE-----\n",
	} {
		if err := VerifyRelease(data, []byte(sig), "qconnect_v3.0.0_linux_amd64.tar.gz", keys); err == nil {
			t.Errorf("%s: VerifyRelease() accepted the signature", name)
		}
	}
	if err := VerifyRelease(data, []byte(good), "qconnect_v3.0.0_linux_amd64.tar.gz", keys); err != nil {
		t.Fatalf("VerifyRelease() refused the intact signature: %v", err)
	}
}
