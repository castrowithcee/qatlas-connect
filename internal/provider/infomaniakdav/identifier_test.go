package infomaniakdav

import (
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// Only the user ID is a plain identifier; the password stays a secret and is redacted.
func TestOnlyTheUserIDRoleIsAnIdentifier(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatalf("Register() = %v", err)
	}
	metadata, _ := reg.ProviderMetadata(Provider)
	for _, role := range metadata.SecretRoles {
		if want := role.Name == roleUserID; role.Identifier != want {
			t.Errorf("role %s: Identifier = %v, want %v", role.Name, role.Identifier, want)
		}
	}
	if len(metadata.SecretRoles) != 2 {
		t.Errorf("roles = %d, want 2", len(metadata.SecretRoles))
	}
}
