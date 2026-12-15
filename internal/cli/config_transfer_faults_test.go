package cli

import (
	"os"
	"strings"
	"testing"
)

// An import with an entry that is faulty here succeeds and names it, and the configuration loads afterwards.
func TestConfigImportTakesOverAFaultyEntry(t *testing.T) {
	file := exportAll(t, transferSource(t))
	text := readFile(t, file)
	at := strings.Index(text, "paths:\n")
	if at < 0 {
		t.Fatalf("the export holds no paths:\n%s", text)
	}
	entry := at + strings.Index(text[at:], "- ")
	end := entry + strings.Index(text[entry:], "\n")
	if err := os.WriteFile(file, []byte(text[:entry]+"- elsewhere:/work"+text[end:]), 0o600); err != nil {
		t.Fatal(err)
	}

	dst := transferTarget(t)
	code, stdout, stderr := runTransfer(t, dst, "config", "import", file, "--yes", "--confirm")
	if code != exitOK || strings.Count(stdout, "faulty, locked until corrected") != 2 {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := runTransfer(t, dst, "connections"); code != exitOK {
		t.Errorf("connections: exit %d, stderr %q", code, stderr)
	}
	if code, _, stderr := runTransfer(t, dst, "config", "validate"); code == exitOK || !strings.Contains(stderr, "paths[0]") {
		t.Errorf("validate: exit %d, stderr %q, want the fault", code, stderr)
	}
}
