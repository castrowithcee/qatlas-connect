package selfupdate

import (
	"strings"
	"testing"
)

func TestConsequencesTextOnWindowsNamesRunningProcesses(t *testing.T) {
	text := ConsequencesText("windows", 2)
	for _, want := range []string{"qconnect mcp", "qconnect tui", "qconnect web", "old version", "2 other qconnect processes",
		"vault process is locked first", "no handover"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
}
