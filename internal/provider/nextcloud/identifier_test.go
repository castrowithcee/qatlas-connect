package nextcloud

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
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

// The user ID shows in output, while the password, the pair, its encoding and the header stay redacted.
func TestOpenRedactsEverythingButTheUserID(t *testing.T) {
	conn := resolvedConnection("reports", "cloud-reader", aliceUserEnv, aliceTokenEnv, mainInstance, "/Reports/")
	conn.Identifiers = []string{roleUserID}
	red := &redact.Redactor{}
	c, err := Open(secret.ForConnection(context.Background(), conn), conn, resolver(red), red)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	pair := aliceUser + ":" + aliceToken
	for _, secretValue := range []string{aliceToken, pair, base64.StdEncoding.EncodeToString([]byte(pair)), c.auth} {
		if strings.Contains(red.Apply("x "+secretValue+" y"), secretValue) {
			t.Errorf("a value that carries the password is not redacted")
		}
	}
	if got := red.Apply("src/" + aliceUser + "/index.ts"); got != "src/"+aliceUser+"/index.ts" {
		t.Errorf("the user ID was redacted: %q", got)
	}
}
