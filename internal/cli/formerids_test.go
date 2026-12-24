package cli

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

// formerIDsConfig is a current-schema file of two GitHub connections, with %s filled per configuration section.
const formerIDsConfig = `version: 4
services:
  gh:
    provider: %s
    base_url: https://api.github.com
credentials:
  cred:
    provider: %s
    type: env
    values:
      token: FORMER_IDS_TOKEN
connections:
  main:
    service: gh
    credential: cred
    targets: [repos/o/r]
    tools: [%s]
    blocked_tools: [%s]
  other:
    service: gh
    credential: cred
    targets: [repos/o/r]
    tools: [github.issues.get]
provider_notes:
  %s: code
defaults:
  connections:
    %s: main
`

// A file that still holds an ID that no provider knows any more locks the connections concerned or is
// refused as a whole; it never releases a tool.
func TestIDsWithoutARenameAreRefused(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	current := []any{"github", "github", "github.issues.get", "github.issues.list", "github", "github"}
	// The same file with current names is sound, so each refusal below comes from the one former name.
	code, stdout, stderr := runTools(t, nil, "config", "validate", "--config",
		writeConfig(t, fmt.Sprintf(formerIDsConfig, current...)))
	if code != exitOK || stderr != "" {
		t.Fatalf("current names: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// validate is what "config validate" says, invoke what a call through the connection ends with.
	for _, tc := range []struct {
		name, former, validate, invoke string
		at                             int
	}{
		{"services provider", "seatable", `unknown provider "seatable"`, "(other-provider)", 0},
		{"credentials provider", "seatable", `unknown provider "seatable"`, "(connection-invalid)", 1},
		{"tools", "github.projectitems.list", "is not a registered tool", "(connection-invalid)", 2},
		{"blocked_tools", "github.projectitems.list", "is not a registered tool", "(connection-invalid)", 3},
		{"provider_notes", "seatable", "provider_notes.seatable: unknown provider",
			"provider_notes.seatable: unknown provider", 4},
	} {
		values := append([]any{}, current...)
		values[tc.at] = tc.former
		cfg := writeConfig(t, fmt.Sprintf(formerIDsConfig, values...))
		code, stdout, stderr = runTools(t, nil, "config", "validate", "--config", cfg)
		if code == exitOK || !strings.Contains(stderr, tc.validate) {
			t.Errorf("%s: validate: exit=%d stdout=%q stderr=%q", tc.name, code, stdout, stderr)
		}
		var reads atomic.Int32
		code, stdout, stderr = runTools(t, &reads, "invoke", "github.issues.get", "--connection", "main",
			"--arg", "repository=o/r", "--arg", "number=1", "--config", cfg)
		if code == exitOK || stdout != "" || reads.Load() != 0 || !strings.Contains(stderr, tc.invoke) {
			t.Errorf("%s: invoke: exit=%d reads=%d stdout=%q stderr=%q", tc.name, code, reads.Load(), stdout, stderr)
		}

	}
}

// A key of defaults.connections that no provider or tool has is named by a warning and leaves the file usable.
func TestDefaultKeyWithoutARenameIsNamedByAWarning(t *testing.T) {
	t.Setenv("QCONNECT_CONFIG", "")
	t.Setenv("QCONNECT_HOME", "")
	for key, want := range map[string]string{
		"github":                   "",
		"github.issues.get":        "",
		"seatable":                 `"seatable" is neither a provider nor a tool`,
		"github.projectitems.list": `"github.projectitems.list" is neither a provider nor a tool`,
		"n8n.users.invite":         `tool "n8n.users.invite" was removed from qconnect`,
	} {
		cfg := writeConfig(t, fmt.Sprintf(formerIDsConfig,
			"github", "github", "github.issues.get", "github.issues.list", "github", key))
		code, stdout, stderr := runTools(t, nil, "config", "validate", "--config", cfg)
		if want != "" {
			want = "defaults.connections: " + want
		}
		if code != exitOK || !strings.Contains(stderr, want) || (want == "") != (stderr == "") ||
			strings.Count(stderr, "\n") > 1 {
			t.Errorf("%s: exit=%d stdout=%q stderr=%q, want %q", key, code, stdout, stderr, want)
		}
	}
}
