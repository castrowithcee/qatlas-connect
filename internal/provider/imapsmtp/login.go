package imapsmtp

import (
	"context"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

const maxLoginName = 256

// resolveLogin reads and checks the login name of a Service with a LoginRole; empty for any other.
func (s *Service) resolveLogin(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver) (string, error) {
	if s.LoginRole == "" {
		return "", nil
	}
	value, err := secrets.Resolve(ctx, resolved.Credential, resolved.Secrets, s.LoginRole)
	if err != nil {
		return "", err
	}
	if !validLogin(value.Secret) {
		return "", &provider.Error{Class: provider.ClassAuth, Op: "open", Message: "the user name is unusable"}
	}
	return value.Secret, nil
}

func validLogin(value string) bool {
	if value == "" || len(value) > maxLoginName || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// loginName is the login name on both servers.
func (c *Client) loginName() string {
	if c.login != "" {
		return c.login
	}
	return c.service.login(c.scope.mailbox)
}

func (s *Service) rejectedLogin() string {
	if s.LoginRole != "" {
		return s.Name + " rejected the user name or password"
	}
	return s.Name + " rejected the mailbox address or password"
}
