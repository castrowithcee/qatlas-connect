package scripts

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// The installer tests run the installers the release build renders from release.json, against a local release
// server, with a temporary HOME and install prefix. The behavior of the templates is tested in the kit.

const installTag = "v9.9.9-test.1"

func readFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// signedRelease returns the files an installer downloads: the archive, checksums.txt and its signature.
func signedRelease(t *testing.T, assets map[string][]byte, archive string, signer ssh.Signer) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		archive:          assets[archive],
		"checksums.txt":  assets["checksums.txt"],
		releaseSignature: releasetest.Sign(t, signer, releaseNamespace, "sha512", assets["checksums.txt"]),
	}
}

// rejectedReleases change a good release into one both installers must refuse, with the message they give.
var rejectedReleases = map[string]struct {
	change  func(t *testing.T, release map[string][]byte, archive string, signer ssh.Signer)
	message string
}{
	"missing signature": {func(_ *testing.T, release map[string][]byte, _ string, _ ssh.Signer) {
		delete(release, releaseSignature)
	}, "download of " + releaseSignature + " failed"},
	"foreign signature": {func(t *testing.T, release map[string][]byte, _ string, _ ssh.Signer) {
		release[releaseSignature] = releasetest.Sign(t, releasetest.NewSigner(t), releaseNamespace, "sha512", release["checksums.txt"])
	}, "signature of checksums.txt is invalid"},
	"signature under another namespace": {func(t *testing.T, release map[string][]byte, _ string, signer ssh.Signer) {
		release[releaseSignature] = releasetest.Sign(t, signer, "qatlas-release", "sha512", release["checksums.txt"])
	}, "signature of checksums.txt is invalid"},
	"wrong checksum": {func(_ *testing.T, release map[string][]byte, archive string, _ ssh.Signer) {
		release[archive] = append([]byte("x"), release[archive]...)
	}, "SHA-256 mismatch"},
}

// seedPrefix puts a previous program into a new install prefix below a new HOME.
func seedPrefix(t *testing.T, program string) (home, prefix string) {
	t.Helper()
	home = filepath.Join(t.TempDir(), "home")
	prefix = filepath.Join(home, ".local")
	if err := os.MkdirAll(filepath.Join(prefix, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefix, "bin", program), []byte("previous program"), 0o755); err != nil {
		t.Fatal(err)
	}
	return home, prefix
}

// snapshot returns every path below dir with the contents of its files.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		all[path] = ""
		if !d.IsDir() {
			all[path] = readFile(t, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// checkInstalled expects the built program, stamped with the release version, and the license below prefix.
func checkInstalled(t *testing.T, home, prefix, program, output string) {
	t.Helper()
	for _, want := range []string{"Installed Qatlas Connect " + installTag, "Next: run `qconnect` (press g"} {
		if !strings.Contains(output, want) {
			t.Errorf("output lacks %q:\n%s", want, output)
		}
	}
	cmd := exec.Command(filepath.Join(prefix, "bin", program), "--version")
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), installTag) {
		t.Errorf("installed program --version = %q, %v", out, err)
	}
	if got := readFile(t, filepath.Join(prefix, "share", "doc", "qconnect", "LICENSE")); got != readFile(t, "../LICENSE") {
		t.Error("installed license differs from LICENSE")
	}
}

// runInstallSh runs script with a clean environment and the given PATH.
func runInstallSh(t *testing.T, script, url, home, prefix, path string) (string, error) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, script)
	cmd.Env = []string{
		"PATH=" + path, "HOME=" + home, "SHELL=/bin/sh", "TMPDIR=" + t.TempDir(),
		"QCONNECT_INSTALL_BASE_URL=" + url, "QCONNECT_INSTALL_PREFIX=" + prefix,
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// pathWithoutSSHKeygen is a PATH that holds the other tools install.sh asks for, but not ssh-keygen.
func pathWithoutSSHKeygen(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, tool := range []string{"curl", "tar", "awk"} {
		target, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestInstallSh(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("install.sh supports Linux and macOS only")
	}
	for _, tool := range []string{"sh", "curl", "tar", "awk", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	assets, signer := buildRelease(t, installTag, runtime.GOOS+"/"+runtime.GOARCH)
	archive := "qconnect_" + installTag + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	script := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(script, assets["install.sh"], 0o600); err != nil {
		t.Fatal(err)
	}
	server := releasetest.NewServer(t)
	good := signedRelease(t, assets, archive, signer)
	refused := func(t *testing.T, release map[string][]byte, path, message string) {
		server.Publish(installTag, release)
		home, prefix := seedPrefix(t, "qconnect")
		before := snapshot(t, home)
		out, err := runInstallSh(t, script, server.URL, home, prefix, path)
		if err == nil || !strings.Contains(out, message) {
			t.Errorf("want failure with %q, got %v:\n%s", message, err, out)
		}
		if !maps.Equal(before, snapshot(t, home)) {
			t.Errorf("the installation changed:\n%s", out)
		}
	}

	t.Run("installs", func(t *testing.T) {
		server.Publish(installTag, good)
		home, prefix := seedPrefix(t, "qconnect")
		out, err := runInstallSh(t, script, server.URL, home, prefix, os.Getenv("PATH"))
		if err != nil {
			t.Fatalf("install.sh failed: %v\n%s", err, out)
		}
		checkInstalled(t, home, prefix, "qconnect", out)
		if got := readFile(t, filepath.Join(prefix, "share", "man", "man1", "qconnect.1")); !strings.Contains(got, installTag) {
			t.Error("manual page lacks the version")
		}
	})
	t.Run("without ssh-keygen", func(t *testing.T) {
		refused(t, good, pathWithoutSSHKeygen(t), "ssh-keygen is required")
	})
	for name, tc := range rejectedReleases {
		t.Run(name, func(t *testing.T) {
			release := maps.Clone(good)
			tc.change(t, release, archive, signer)
			refused(t, release, os.Getenv("PATH"), tc.message)
		})
	}
}
