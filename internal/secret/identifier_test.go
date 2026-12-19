package secret

import (
	"context"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func identifierFixture(identifiers []string) (*Resolver, *redact.Redactor, *config.Resolved) {
	env := map[string]string{"ID_VAR": "workdesk", "PW_VAR": "tidy-sample-phrase"}
	red := &redact.Redactor{}
	resolved := &config.Resolved{
		Credential: "files",
		Secrets: config.Credential{Type: config.CredentialTypeEnv,
			Values: map[string]string{"user-id": "ID_VAR", "app-password": "PW_VAR"}},
		Identifiers: identifiers,
	}
	return NewWith(func(name string) string { return env[name] }, nil, nil, red), red, resolved
}

// A role declared as a plain identifier is delivered but never redacted; every other role of the same
// credential still is.
func TestIdentifierRoleIsNotRedacted(t *testing.T) {
	r, red, resolved := identifierFixture([]string{"user-id"})
	ctx := ForConnection(context.Background(), resolved)
	for _, role := range []string{"user-id", "app-password"} {
		value, err := r.Resolve(ctx, resolved.Credential, resolved.Secrets, role)
		if err != nil || value.Secret == "" {
			t.Fatalf("Resolve(%s) = %q, %v", role, value.Secret, err)
		}
	}
	got := red.Apply("src/workdesk/index.ts tidy-sample-phrase")
	if !strings.Contains(got, "src/workdesk/index.ts") {
		t.Errorf("the identifier was redacted: %q", got)
	}
	if strings.Contains(got, "tidy-sample-phrase") {
		t.Errorf("the password was not redacted: %q", got)
	}
}

// Without the declaration, or for a request bound to no connection, every role is redacted.
func TestRoleWithoutIdentifierDeclarationIsRedacted(t *testing.T) {
	for name, bound := range map[string]bool{"no identifiers": true, "unbound": false} {
		t.Run(name, func(t *testing.T) {
			r, red, resolved := identifierFixture(nil)
			ctx := context.Background()
			if bound {
				ctx = ForConnection(ctx, resolved)
			} else {
				resolved.Identifiers = []string{"user-id"}
			}
			if _, err := r.Resolve(ctx, resolved.Credential, resolved.Secrets, "user-id"); err != nil {
				t.Fatalf("Resolve() = %v", err)
			}
			if got := red.Apply("src/workdesk/index.ts"); strings.Contains(got, "workdesk") {
				t.Errorf("the value was not redacted: %q", got)
			}
		})
	}
}
