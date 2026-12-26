package manage

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// consentTrust is the trust of the client that sends the secrets of entry for a consent, which runs outside
// a request bound to a connection: sealed for a vault credential unless the vault is known not to exist yet.
func (s *Service) consentTrust(entry config.Credential) provider.Trust {
	if entry.Type != config.CredentialTypeVault {
		return provider.Trust{}
	}
	trust := provider.Trust{Sealed: true}
	if v := s.vault(); v != nil {
		state, err := v.State()
		trust.Sealed = err != nil || state != vault.StateAbsent
	}
	return trust
}

// exchange redeems the authorization code, under the settings of the vault as consentTrust seals it.
func (c *Consent) exchange(ctx context.Context, code string) (provider.Token, error) {
	ctx, proxyIgnored := provider.WatchIgnoredProxy(secret.WithVaultSettings(ctx, c.svc.vault()))
	token, err := c.oauth.Exchange(ctx, c.secrets, code, c.verifier, c.redirect)
	if proxyIgnored() {
		err = provider.NameIgnoredProxy(err)
	}
	return token, err
}
