package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// Every text about a certificate names the test in the editor first; an agent is told that it cannot trust
// one, and gets no command that would.
func TestCertificateAdviceNamesTheEditorFirst(t *testing.T) {
	for _, r := range []route{routeMCP, routeAgent, routeCLI} {
		step := tlsStep(r)
		editor, other := strings.Index(step, "'qconnect tui'"), strings.Index(step, "check the server certificate")
		if editor < 0 || other < editor {
			t.Errorf("route %v: %q does not name the editor first", r, step)
		}
		if agent := r != routeCLI; agent != strings.Contains(step, "an agent cannot") ||
			agent && strings.Contains(step, "certificates set") {
			t.Errorf("route %v: %q", r, step)
		}
	}
	if text := provider.Explain(provider.ClassTLS, "the provider"); !strings.Contains(text, "'qconnect tui'") {
		t.Errorf("explanation = %q", text)
	}
}
