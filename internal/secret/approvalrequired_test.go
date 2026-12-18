package secret

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A refusal in a vault without any approval says that the connections have to be approved again; any other
// refusal does not.
func TestApprovalRequiredErrorTellsMissingApprovals(t *testing.T) {
	const again = "has to be approved again"
	plain := &ApprovalRequiredError{Connection: "wiki", Credential: "wiki-reader"}
	missing := &ApprovalRequiredError{Connection: "wiki", Credential: "wiki-reader", Missing: true}
	if strings.Contains(plain.Error(), again) || !strings.Contains(missing.Error(), again) {
		t.Errorf("Error() = %q and %q", plain.Error(), missing.Error())
	}
	if !errors.Is(missing, vault.ErrApprovalRequired) {
		t.Error("the error does not unwrap to vault.ErrApprovalRequired")
	}
	if got := (&Resolver{}).refusal("wiki", "wiki-reader"); got.Missing {
		t.Error("a resolver without a vault reports missing approvals")
	}
}
