package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestTargetDialogScriptFillsTheFields runs the served script itself. CI has Node, so a missing one fails there
// instead of skipping the only test of the script.
func TestTargetDialogScriptFillsTheFields(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is missing in CI")
		}
		t.Skip("node is not installed")
	}
	script := filepath.Join(t.TempDir(), "target-dialog.js")
	if err := os.WriteFile(script, scripts["target-dialog.js"], 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), node, filepath.Join("testdata", "target-dialog.test.js"), script).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
