package manage

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// CredentialDeleted is the outcome of DeleteCredential.
type CredentialDeleted struct {
	// Config is the configuration as saved.
	Config *config.Config
	// Revocation is what revoking the consent of the credential did, nil when it held none.
	Revocation *Revocation
	// ProcessWarning is the redacted warning of handing the removed refresh token on to a vault process.
	ProcessWarning string
	// Warning is the redacted warning of the connection log, "" for none.
	Warning string
}

// DeleteCredential removes the credential name from cfg, which was loaded at rev. A credential that holds a
// consent first has its refresh token revoked and removed through DeleteSecret, and is removed even when the
// provider did not confirm the revocation; when the refresh token cannot be removed, the credential stays.
// The other secrets of the credential are left where they are. A credential a connection still uses is
// refused before anything is sent, and so is a file that changed since rev, with a *config.ConflictError.
func (s *Service) DeleteCredential(ctx context.Context, cfg *config.Config, rev config.Revision, name string) (CredentialDeleted, error) {
	var out CredentialDeleted
	candidate := cfg.Clone()
	if err := candidate.DeleteCredential(name); err != nil {
		return out, err
	}
	if entry := cfg.Credentials[name]; entryHoldsConsent(cfg, entry) {
		// The save below checks the revision too, but a revocation cannot be taken back.
		if err := s.unchangedSince(rev); err != nil {
			return out, err
		}
		removed, err := s.DeleteSecret(ctx, cfg, SecretWrite{
			Name: name, Entry: entry, Role: config.RoleRefreshToken, Approval: ApprovalNone,
		})
		out.Revocation, out.ProcessWarning = removed.Revocation, removed.ProcessWarning
		if err != nil && !errors.Is(err, secret.ErrNoEntry) {
			return out, err
		}
	}
	warning, err := s.SaveConfig(cfg, candidate, rev)
	if err != nil {
		return out, err
	}
	out.Config, out.Warning = candidate, warning
	return out, nil
}

// unchangedSince returns a *config.ConflictError when the configuration file no longer has revision rev.
func (s *Service) unchangedSince(rev config.Revision) error {
	_, now, err := s.store.Snapshot()
	if err != nil && !errors.As(err, new(*config.NotFoundError)) {
		return err
	}
	if now != rev {
		return &config.ConflictError{Path: s.store.Path()}
	}
	return nil
}
