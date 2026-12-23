package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const canaryAgentToken = "qat_takeover_canary"

// takeoverDirs returns a project and a home directory of the test's own.
func takeoverDirs(t *testing.T) (project, home string) {
	t.Helper()
	root := t.TempDir()
	project, home = filepath.Join(root, "project"), filepath.Join(root, "home")
	for _, dir := range []string{project, home} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return project, home
}

func writeEnvFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readEnvFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
}

func TestFindAgentTokenReadsOnlyTheCurrentNames(t *testing.T) {
	project, _ := takeoverDirs(t)
	env := map[string]string{"QATLAS_AGENT_TOKEN": "o"}
	if value, _, err := FindAgentToken(project, "", func(k string) string { return env[k] }); err != nil || value != "" {
		t.Fatalf("old variable = %q, %v, want none", value, err)
	}
	current := writeEnvFile(t, filepath.Join(project, agentEnvPath), "QATLAS_AGENT_TOKEN=o\n")
	writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), "QATLAS_AGENT_TOKEN=earlier\n")
	// The current file decides alone: an old line in it is no token, and the earlier file is not taken over.
	if value, source, err := FindAgentToken(project, "", nil); err != nil || value != "" || source != current {
		t.Fatalf("old line = %q from %q, %v, want none decided by %q", value, source, err, current)
	}
	if got := readEnvFile(t, current); got != "QATLAS_AGENT_TOKEN=o\n" {
		t.Errorf("the current file was changed: %q", got)
	}
}

func TestFindAgentTokenTakesOverTheEarlierFile(t *testing.T) {
	project, home := takeoverDirs(t)
	content := "# mine\nQATLAS_AGENT_TOKEN=" + canaryAgentToken + "\nOTHER=x\n"
	earlier := writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), content)
	writeEnvFile(t, filepath.Join(home, agentEnvPath), "QCONNECT_AGENT_TOKEN=qat_home\n")
	deep := filepath.Join(project, "src")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(project, agentEnvPath)

	for range 2 {
		value, source, err := FindAgentToken(deep, home, nil)
		if err != nil || value != canaryAgentToken || source != current {
			t.Fatalf("FindAgentToken() = %q from %q, %v", value, source, err)
		}
	}
	if got, want := readEnvFile(t, current), strings.Replace(content, "QATLAS_", "QCONNECT_", 1); got != want {
		t.Errorf("current file = %q, want %q", got, want)
	}
	if got := readEnvFile(t, earlier); got != content {
		t.Errorf("earlier file = %q, want it unchanged", got)
	}
	if got := readEnvFile(t, filepath.Join(filepath.Dir(current), ".gitignore")); got != "*\n" {
		t.Errorf(".gitignore = %q", got)
	}
	if entries, _ := os.ReadDir(filepath.Dir(current)); len(entries) != 2 {
		t.Errorf("entries = %v, want the file and .gitignore only", entries)
	}
	if info, err := os.Stat(current); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v, want 0600", info.Mode(), err)
	}
	// Afterwards only the current file counts.
	writeEnvFile(t, earlier, "QATLAS_AGENT_TOKEN=changed\n")
	if value, _, _ := FindAgentToken(deep, home, nil); value != canaryAgentToken {
		t.Errorf("after a change of the earlier file = %q", value)
	}
}

func TestFindAgentTokenTakesOverInTheHomeDirectoryAndAnExistingFolder(t *testing.T) {
	project, home := takeoverDirs(t)
	writeEnvFile(t, filepath.Join(home, earlierAgentEnvPath), "QCONNECT_AGENT_TOKEN=\nQATLAS_AGENT_TOKEN=h\n")
	connect := filepath.Dir(filepath.Join(home, agentEnvPath))
	if err := os.MkdirAll(connect, 0o755); err != nil {
		t.Fatal(err)
	}
	if value, _, err := FindAgentToken(project, home, nil); err != nil || value != "h" {
		t.Fatalf("FindAgentToken() = %q, %v", value, err)
	}
	if _, err := os.Lstat(filepath.Join(connect, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf("an existing folder got a .gitignore: %v", err)
	}
}

func TestCurrentAgentEnv(t *testing.T) {
	for in, want := range map[string]string{
		"QATLAS_AGENT_TOKEN=a":                            "QCONNECT_AGENT_TOKEN=a",
		"QATLAS_AGENT_TOKEN=a\nQCONNECT_AGENT_TOKEN=b\n":  "QATLAS_AGENT_TOKEN=a\nQCONNECT_AGENT_TOKEN=b\n",
		"QATLAS_AGENT_TOKEN=a\nQCONNECT_AGENT_TOKEN=\"\"": "QCONNECT_AGENT_TOKEN=a\n",
		"OTHER=QATLAS_AGENT_TOKEN\r\n":                    "OTHER=QATLAS_AGENT_TOKEN\r\n",
	} {
		if got := string(currentAgentEnv([]byte(in))); got != want {
			t.Errorf("currentAgentEnv(%q) = %q, want %q", in, got, want)
		}
	}
}

// Nothing but a regular file behind real directories is taken over. The search stops there with an error that
// names the way by hand, rather than using a token from further up, and writes nothing.
func TestFindAgentTokenRefusesWhatIsNotARegularFileInTheProject(t *testing.T) {
	line := "QATLAS_AGENT_TOKEN=" + canaryAgentToken + "\n"
	for name, setup := range map[string]func(t *testing.T, project, outside string){
		"the file is a link": func(t *testing.T, project, outside string) {
			symlink(t, writeEnvFile(t, filepath.Join(outside, "t"), line), filepath.Join(project, earlierAgentEnvPath))
		},
		"the file is a directory": func(t *testing.T, project, outside string) {
			if err := os.MkdirAll(filepath.Join(project, earlierAgentEnvPath), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"the file is too large": func(t *testing.T, project, outside string) {
			writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), line+strings.Repeat("#", maxAgentEnv))
		},
		".qatlas is a link": func(t *testing.T, project, outside string) {
			writeEnvFile(t, filepath.Join(outside, "local", "agent.env"), line)
			symlink(t, outside, filepath.Join(project, ".qatlas"))
		},
		"local is a link": func(t *testing.T, project, outside string) {
			writeEnvFile(t, filepath.Join(outside, "agent.env"), line)
			symlink(t, outside, filepath.Join(project, ".qatlas", "local"))
		},
		"connect is a link": func(t *testing.T, project, outside string) {
			writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), line)
			symlink(t, outside, filepath.Join(project, ".qatlas", "local", "connect"))
		},
		"connect is a file": func(t *testing.T, project, outside string) {
			writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), line)
			writeEnvFile(t, filepath.Join(project, ".qatlas", "local", "connect"), "x")
		},
	} {
		t.Run(name, func(t *testing.T) {
			project, home := takeoverDirs(t)
			writeEnvFile(t, filepath.Join(home, agentEnvPath), "QCONNECT_AGENT_TOKEN=qat_home\n")
			outside := t.TempDir()
			setup(t, project, outside)

			value, _, err := FindAgentToken(project, home, nil)
			if value != "" || err == nil {
				t.Fatalf("FindAgentToken() = %q, %v, want an error", value, err)
			}
			if strings.Contains(err.Error(), canaryAgentToken) {
				t.Errorf("the error carries the token: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(outside, "agent.env")); name == "connect is a link" && !os.IsNotExist(err) {
				t.Errorf("written outside the project: %v", err)
			}
			if info, err := os.Lstat(filepath.Join(project, agentEnvPath)); err == nil && info.Mode().IsRegular() &&
				name != ".qatlas is a link" && name != "local is a link" {
				t.Error("a current file was written")
			}
		})
	}
}

// An existing entry at the current place is never replaced, whatever it is.
func TestFindAgentTokenNeverReplacesTheCurrentEntry(t *testing.T) {
	project, _ := takeoverDirs(t)
	writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), "QATLAS_AGENT_TOKEN="+canaryAgentToken+"\n")
	current := filepath.Join(project, agentEnvPath)
	symlink(t, "nowhere", current)

	value, _, err := FindAgentToken(project, "", nil)
	if value != "" || err == nil || strings.Contains(err.Error(), canaryAgentToken) {
		t.Fatalf("FindAgentToken() = %q, %v, want an error without the token", value, err)
	}
	if target, err := os.Readlink(current); err != nil || target != "nowhere" {
		t.Errorf("current entry = %q, %v, want it unchanged", target, err)
	}
}

func TestFindAgentTokenTellsTheWayByHandWhenWritingFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a read-only directory does not stop this user")
	}
	project, _ := takeoverDirs(t)
	earlier := writeEnvFile(t, filepath.Join(project, earlierAgentEnvPath), "QATLAS_AGENT_TOKEN="+canaryAgentToken+"\n")
	local := filepath.Dir(earlier)
	if err := os.Chmod(local, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(local, 0o700) })

	value, _, err := FindAgentToken(project, "", nil)
	if value != "" || err == nil || !strings.Contains(err.Error(), "by hand") ||
		!strings.Contains(err.Error(), filepath.Join(project, agentEnvPath)) ||
		strings.Contains(err.Error(), canaryAgentToken) {
		t.Fatalf("FindAgentToken() = %q, %v", value, err)
	}
}
