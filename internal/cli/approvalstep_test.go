package cli

import (
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/output"
)

// An approval alone does not help a connection whose own credential is not in the vault.
func TestApprovalStepForAnOwnCredentialOutsideTheVault(t *testing.T) {
	const agent = "an agent cannot change this; ask the user to store the connection's own credential in the vault " +
		"in 'qconnect tui' and then approve the connection"
	err := &secret.ApprovalRequiredError{Connection: "wiki", Credential: "shared", OwnOutside: "reader"}
	if got := codeFor(err); got != output.CodeApprovalRequired {
		t.Errorf("code = %q, want approval-required", got)
	}
	for r, want := range map[route]string{
		routeCLI: "store the connection's own credential in the vault in 'qconnect tui', then approve the connection " +
			"there or with 'qconnect vault approve'",
		routeAgent: agent,
		routeMCP:   agent,
	} {
		if got := nextStep(err, r); got != want {
			t.Errorf("route %d: step = %q, want %q", r, got, want)
		}
	}
}
