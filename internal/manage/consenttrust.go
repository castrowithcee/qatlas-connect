package manage

import (
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// consentTrust is the trust of the client that sends the secrets of entry for a consent, which runs outside
// a request bound to a connection: sealed for a vault credential unless the vault is known to be
// unencrypted, the way storedRole reads it.
func (s *Service) consentTrust(entry config.Credential) provider.Trust {
	if entry.Type != config.CredentialTypeVault {
		return provider.Trust{}
	}
	trust := provider.Trust{Sealed: true}
	if v := s.vault(); v != nil {
		state, err := v.State()
		trust.Sealed = err != nil || state != vault.StateUnencrypted && state != vault.StateAbsent
	}
	return trust
}
