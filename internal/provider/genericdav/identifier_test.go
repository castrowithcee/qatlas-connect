package genericdav

import "testing"

// Only the user name is a plain identifier; the password stays a secret and is redacted.
func TestOnlyTheUsernameRoleIsAnIdentifier(t *testing.T) {
	for _, role := range metadata.SecretRoles {
		if want := role.Name == roleUsername; role.Identifier != want {
			t.Errorf("role %s: Identifier = %v, want %v", role.Name, role.Identifier, want)
		}
	}
}
