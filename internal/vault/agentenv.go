package vault

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// AgentTokenEnv is the environment variable an agent token is read from first, and the key of the line an
// agent.env file carries it in.
const AgentTokenEnv = "QCONNECT_AGENT_TOKEN"

// agentEnvPath is where an agent.env file sits below a project directory or the home directory.
var agentEnvPath = filepath.Join(".qatlas", "local", "connect", "agent.env")

// maxAgentEnv bounds what is read of one agent.env file.
const maxAgentEnv = 64 << 10

// FindAgentToken returns the agent token a run in dir presents, and where it came from: AgentTokenEnv when
// getenv has a value for it; else the nearest .qatlas/local/connect/agent.env in dir or a directory above
// it; else ~/.qatlas/local/connect/agent.env below home. A directory without that file but with the one of
// an earlier version has it taken over first (see adoptAgentEnv). The nearest file found decides alone: one
// without a QCONNECT_AGENT_TOKEN line yields no token, rather than one from further up. value is "" when there
// is none. A person writes these files. An error never quotes a file's content.
func FindAgentToken(dir, home string, getenv func(string) string) (value, source string, err error) {
	if getenv != nil {
		if value := strings.TrimSpace(getenv(AgentTokenEnv)); value != "" {
			return value, AgentTokenEnv, nil
		}
	}
	for _, base := range agentEnvBases(dir, home) {
		path := filepath.Join(base, agentEnvPath)
		value, found, err := readAgentEnv(path)
		if err == nil && !found {
			var taken bool
			if taken, err = adoptAgentEnv(base); taken {
				value, found, err = readAgentEnv(path)
				if err == nil && !found {
					err = fmt.Errorf("cannot read %s", path)
				}
			}
		}
		if err != nil {
			return "", path, err
		}
		if found {
			return value, path, nil
		}
	}
	return "", "", nil
}

// agentEnvBases returns the directories that may hold an agent.env file, in the order they are searched.
func agentEnvBases(dir, home string) []string {
	var bases []string
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			for current := abs; ; {
				bases = append(bases, current)
				parent := filepath.Dir(current)
				if parent == current {
					break
				}
				current = parent
			}
		}
	}
	if home != "" {
		bases = append(bases, home)
	}
	return bases
}

// readAgentEnv reads the QCONNECT_AGENT_TOKEN line of the agent.env file at path. found is false when the file
// does not exist; an existing file without the line yields "" and found true.
func readAgentEnv(path string) (value string, found bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("cannot read %s", path)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.IsDir() {
		return "", false, fmt.Errorf("cannot read %s: not a file", path)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxAgentEnv))
	if err != nil {
		return "", false, fmt.Errorf("cannot read %s", path)
	}
	defer clear(data)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		key, rest, ok := strings.Cut(scanner.Text(), "=")
		if !ok || strings.TrimSpace(key) != AgentTokenEnv {
			continue
		}
		value = unquote(strings.TrimSpace(rest))
	}
	return value, true, nil
}

// unquote strips one pair of matching quotes around v.
func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}
