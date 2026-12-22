package cli

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// forwardAccessCheck is vaultAccessCheck for the forward credentials a connection releases. The resolver is
// asked for only where discovery has such a credential to report.
func forwardAccessCheck(ctx context.Context, resolver func() (*secret.Resolver, error)) application.ForwardCheck {
	return func(resolved *config.Resolved, ref secret.ForwardRef) error {
		secrets, err := resolver()
		if err != nil {
			return nil
		}
		return secrets.UsableForwarded(contextOrBackground(ctx), resolved, ref)
	}
}

// resolver returns the resolver of the server, which lives as long as it does and is built under the same
// lock as the core.
func (s *mcpServer) resolver() (*secret.Resolver, error) {
	s.coreMu.Lock()
	defer s.coreMu.Unlock()
	return s.opts.resolver()
}

func (s *mcpServer) describe(ctx context.Context, core *application.Core, raw json.RawMessage) (any, error) {
	var request application.DescribeRequest
	if err := decodeMCPArguments(raw, &request); err != nil {
		return nil, err
	}
	core.SetForwardCheck(forwardAccessCheck(ctx, s.resolver))
	response, err := core.Describe(request)
	if err != nil || request.Full {
		return response, err
	}
	return response.Compact(), nil
}
