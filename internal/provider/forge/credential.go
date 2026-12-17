package forge

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// tokenOf gives probe the token of the connection, resolved only when the probe needs it.
func tokenOf(ctx context.Context, p *product, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) func() (string, provider.Trust, error) {
	return func() (string, provider.Trust, error) {
		value, err := resolveToken(ctx, p, resolved, secrets, red)
		return value.Secret, provider.TrustOf(value), err
	}
}

// resolveToken reads the token of the connection and registers it with the redactor.
func resolveToken(ctx context.Context, p *product, resolved *config.Resolved, secrets *secret.Resolver,
	red *redact.Redactor) (secret.Value, error) {
	if secrets == nil {
		return secret.Value{}, provider.Fail("open", "no credential resolver was configured")
	}
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, roleToken)
	if err != nil {
		return secret.Value{}, err
	}
	if !provider.ValidHeaderToken(value.Secret) {
		return secret.Value{}, &provider.Error{Class: provider.ClassAuth, Op: "open", Message: "the " + p.name + " token is unusable"}
	}
	if red != nil {
		red.Add(value.Secret, "token "+value.Secret)
	}
	return value, nil
}
