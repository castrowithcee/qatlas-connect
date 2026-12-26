package scripts

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"
)

// psShells lists the PowerShell flavours to run install.ps1 with: Windows PowerShell 5.1, and PowerShell 7
// where it is installed.
func psShells() []string {
	var shells []string
	for _, name := range []string{"powershell.exe", "pwsh"} {
		if p, err := exec.LookPath(name); err == nil {
			shells = append(shells, p)
		}
	}
	return shells
}

// runInstallPS1 pipes script into Invoke-Expression, like `irm ... | iex`, with errors made fatal. The user
// PATH is a file and every profile directory is temporary, so the real machine is never touched.
func runInstallPS1(t *testing.T, shell, script, url, home, prefix, pathFile string, env ...string) (string, error) {
	t.Helper()
	command := "$ErrorActionPreference = 'Stop'; Get-Content -Raw -LiteralPath '" + script + "' | Invoke-Expression"
	cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", command)
	cmd.Env = append(os.Environ(),
		"USERPROFILE="+home, "HOME="+home, "LOCALAPPDATA="+filepath.Join(home, "local"),
		"TEMP="+t.TempDir(), "TMP="+t.TempDir(),
		"QCONNECT_VERSION=",
		"QCONNECT_INSTALL_BASE_URL="+url,
		"QCONNECT_INSTALL_PREFIX="+prefix,
		"QCONNECT_INSTALL_USER_PATH_FILE="+pathFile,
	)
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// userPathRegistry returns the real HKCU PATH so the test can prove it stays unchanged.
func userPathRegistry() string {
	out, _ := exec.Command("reg", "query", `HKCU\Environment`, "/v", "Path").CombinedOutput()
	return string(out)
}

func TestInstallPS1(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("install.ps1 runs on Windows only")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen is not installed")
	}
	assets, signer := buildRelease(t, installTag, "windows/amd64")
	archive := "qconnect_" + installTag + "_windows_amd64.zip"
	script := filepath.Join(t.TempDir(), "install.ps1")
	if err := os.WriteFile(script, assets["install.ps1"], 0o600); err != nil {
		t.Fatal(err)
	}
	server := releasetest.NewServer(t)
	good := signedRelease(t, assets, archive, signer)
	realPath := userPathRegistry()
	t.Cleanup(func() {
		if got := userPathRegistry(); got != realPath {
			t.Errorf("the real user PATH changed:\n%s\n-->\n%s", realPath, got)
		}
	})
	refused := func(t *testing.T, shell string, release map[string][]byte, message string, env ...string) {
		server.Publish(installTag, release)
		home, prefix := seedPrefix(t, "qconnect.exe")
		pathFile := filepath.Join(t.TempDir(), "user-path.txt")
		before := snapshot(t, prefix)
		out, err := runInstallPS1(t, shell, script, server.URL, home, prefix, pathFile, env...)
		if err == nil || !strings.Contains(out, message) {
			t.Errorf("want failure with %q, got %v:\n%s", message, err, out)
		}
		if _, err := os.Stat(pathFile); !os.IsNotExist(err) || !maps.Equal(before, snapshot(t, prefix)) {
			t.Errorf("the installation changed:\n%s", out)
		}
	}

	for _, shell := range psShells() {
		t.Run(strings.TrimSuffix(strings.ToLower(filepath.Base(shell)), ".exe"), func(t *testing.T) {
			t.Run("installs", func(t *testing.T) {
				server.Publish(installTag, good)
				installsWithPS1(t, shell, script, server.URL)
			})
			t.Run("without ssh-keygen", func(t *testing.T) {
				root := os.Getenv("SystemRoot")
				refused(t, shell, good, "ssh-keygen", "PATH="+filepath.Join(root, "System32")+";"+root)
			})
			for name, tc := range rejectedReleases {
				t.Run(name, func(t *testing.T) {
					release := maps.Clone(good)
					tc.change(t, release, archive, signer)
					refused(t, shell, release, tc.message)
				})
			}
		})
	}
}

func installsWithPS1(t *testing.T, shell, script, url string) {
	t.Helper()
	home, prefix := seedPrefix(t, "qconnect.exe")
	pathFile := filepath.Join(t.TempDir(), "user-path.txt")
	out, err := runInstallPS1(t, shell, script, url, home, prefix, pathFile)
	if err != nil {
		t.Fatalf("install.ps1 failed: %v\n%s", err, out)
	}
	checkInstalled(t, home, prefix, "qconnect.exe", out)
	if got := readFile(t, pathFile); got != filepath.Join(prefix, "bin") {
		t.Errorf("user PATH = %q", got)
	}
}
