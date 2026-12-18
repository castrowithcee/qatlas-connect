package infomaniakdav

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// ListTargets reads the calendars or address books the credential reaches.
func ListTargets(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver, red *redact.Redactor,
	req config.TargetListRequest) (config.TargetPage, error) {
	return tools.ListTargets(ctx, resolved, secrets, red, req)
}

// ResolveTargetURL resolves nothing: Infomaniak URLs carry no usable collection IDs.
func ResolveTargetURL(_ context.Context, _ *config.Resolved, _ *secret.Resolver, _ *redact.Redactor,
	_, _ string) ([]config.TargetEntry, error) {
	return nil, nil
}
