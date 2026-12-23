package vault

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// earlierAgentEnvPath is where the agent.env file of an earlier version sits, and earlierAgentTokenEnv the
// key of its line.
var earlierAgentEnvPath = filepath.Join(".qatlas", "local", "agent.env")

const earlierAgentTokenEnv = "QATLAS_AGENT_TOKEN"

// adoptAgentEnv takes over the agent.env file of an earlier version in base where base has no current one:
// a copy at agentEnvPath, readable by the user alone, whose token line carries AgentTokenEnv. The earlier
// file stays. taken is false where base has no earlier file.
//
// Only a regular file behind real directories is taken over, and every access goes through an os.Root of
// base, so no symbolic link leads it out of base, not even one put there meanwhile. An existing file is never
// replaced, and the new one appears complete or not at all.
func adoptAgentEnv(base string) (taken bool, err error) {
	earlier := filepath.Join(base, earlierAgentEnvPath)
	if _, err := os.Lstat(earlier); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	fail := func(reason string) (bool, error) {
		return false, fmt.Errorf("cannot take over %s: %s; do it by hand: copy it to %s, name the variable %s in "+
			"it, make it readable by you alone, and keep it out of version control", earlier, reason,
			filepath.Join(base, agentEnvPath), AgentTokenEnv)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return fail("its directory cannot be opened")
	}
	defer root.Close()

	connect := filepath.Dir(agentEnvPath)
	for _, dir := range []string{".qatlas", filepath.Dir(earlierAgentEnvPath)} {
		if info, err := root.Lstat(dir); err != nil || !info.IsDir() {
			return fail(dir + " is a link or no directory")
		}
	}
	data, err := readRegular(root, earlierAgentEnvPath)
	if err != nil {
		return fail(err.Error())
	}
	defer clear(data)
	content := currentAgentEnv(data)
	defer clear(content)

	switch info, err := root.Lstat(connect); {
	case errors.Is(err, fs.ErrNotExist):
		if err := createIgnoredDir(root, connect); err != nil {
			return fail(connect + " cannot be created")
		}
	case err != nil || !info.IsDir():
		return fail(connect + " is a link or no directory")
	}
	if err := writeNew(root, agentEnvPath, content); err != nil {
		return fail(agentEnvPath + " cannot be written")
	}
	return true, nil
}

// readRegular reads the regular file name below root, at most maxAgentEnv bytes. An error names no content.
func readRegular(root *os.Root, name string) ([]byte, error) {
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errors.New("it is not a regular file")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, errors.New("it cannot be read")
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !os.SameFile(before, info) {
		return nil, errors.New("it changed while being read")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAgentEnv+1))
	if err != nil || len(data) > maxAgentEnv {
		clear(data)
		return nil, errors.New("it cannot be read whole")
	}
	return data, nil
}

// currentAgentEnv returns a copy of the content of an earlier agent.env file with its token line under
// AgentTokenEnv. A file that already has a token under that key stays as it is, since that one counted.
func currentAgentEnv(data []byte) []byte {
	lines := bytes.SplitAfter(data, []byte("\n"))
	keyOf := func(line []byte) (key, value string) {
		k, v, ok := strings.Cut(string(line), "=")
		if !ok {
			return "", ""
		}
		return strings.TrimSpace(k), unquote(strings.TrimSpace(v))
	}
	for _, line := range lines {
		if key, value := keyOf(line); key == AgentTokenEnv && value != "" {
			return bytes.Clone(data)
		}
	}
	var out []byte
	for _, line := range lines {
		switch key, _ := keyOf(line); key {
		case AgentTokenEnv:
			// An empty line of the current key would override the renamed one.
		case earlierAgentTokenEnv:
			out = append(out, bytes.Replace(line, []byte(earlierAgentTokenEnv), []byte(AgentTokenEnv), 1)...)
		default:
			out = append(out, line...)
		}
	}
	return out
}

// createIgnoredDir creates the directory name with a .gitignore that keeps all of it out of version
// control. A directory that is there already stays as it is.
func createIgnoredDir(root *os.Root, name string) error {
	if err := root.Mkdir(name, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	ignore := filepath.Join(name, ".gitignore")
	if err := root.WriteFile(ignore, []byte("*\n"), 0o644); err != nil {
		// Without it the next attempt must create the directory again.
		_ = root.Remove(ignore)
		_ = root.Remove(name)
		return err
	}
	return nil
}

// writeNew writes content to the file name, mode 0600, complete or not at all. A file that is there already
// stays and is no error.
func writeNew(root *os.Root, name string, content []byte) (err error) {
	staged := filepath.Join(filepath.Dir(name), ".agent.env-"+rand.Text())
	f, err := root.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(staged) }()
	// The umask may have taken bits away; Windows knows no such mode.
	if err = f.Chmod(0o600); runtime.GOOS == "windows" {
		err = nil
	}
	if err == nil {
		_, err = f.Write(content)
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	// A hard link, unlike a rename, never replaces an entry.
	if err := root.Link(staged, name); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}
