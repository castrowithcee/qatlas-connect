package secret

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// A connection whose own credential is not in the vault cannot be approved, so the refusal names that
// credential instead of a missing approval.
func TestForwardRefusalNamesAnOwnCredentialOutsideTheVault(t *testing.T) {
	r, _, _ := encryptedForwardVault(t)
	for _, tt := range []struct{ own, want string }{
		{config.CredentialTypeEnv, credName},
		{config.CredentialTypeKeyring, credName},
		{config.CredentialTypeVault, ""},
	} {
		t.Run(tt.own, func(t *testing.T) {
			resolved := releasingConnection("wiki", "user", "pass")
			resolved.Secrets.Type = tt.own
			ref := sharedRef(resolved)
			_, resolveErr := r.ResolveForwarded(ForConnection(context.Background(), resolved), ref)
			for name, err := range map[string]error{"ResolveForwarded": resolveErr,
				"UsableForwarded": r.UsableForwarded(context.Background(), resolved, ref)} {
				var refused *ApprovalRequiredError
				if !errors.As(err, &refused) || refused.OwnOutside != tt.want {
					t.Fatalf("%s() = %v, want a refusal with the own credential %q", name, err, tt.want)
				}
				outside := strings.Contains(err.Error(), "own credential "+credName+" from elsewhere")
				if outside != (tt.want != "") || strings.Contains(err.Error(), "is not approved") == outside {
					t.Errorf("%s() = %q", name, err)
				}
			}
		})
	}
}
