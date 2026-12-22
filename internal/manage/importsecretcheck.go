package manage

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// storedAnswer is what the store of a credential said about its secrets.
type storedAnswer int

const (
	storedNone storedAnswer = iota
	storedHeld
	storedUnknown
)

// noteStoredSecrets sorts the created and replaced credentials the file brings no secret for into the lists
// of the plan, by what the store each has after the import holds under its name. It writes nothing.
func (s *Service) noteStoredSecrets(p *ImportPlan) {
	for _, e := range p.Entries {
		if e.Section != ImportCredentials || e.Action == ImportActionSkip || p.secrets[e.Name] != nil {
			continue
		}
		cred := p.cfg.Credentials[e.Name]
		replaced := e.Action == ImportActionReplace
		switch {
		case replaced && (cred.Type == config.CredentialTypeEnv || cred.Type == p.before.Credentials[e.Name].Type):
			p.CredentialsKeepSecret = append(p.CredentialsKeepSecret, e.Name)
		case cred.Type == config.CredentialTypeEnv:
		default:
			switch s.storedSecret(p.cfg, e.Name, cred) {
			case storedHeld:
				p.CredentialsTakeStoredSecret = append(p.CredentialsTakeStoredSecret, e.Name)
			case storedUnknown:
				p.CredentialsSecretUnchecked = append(p.CredentialsSecretUnchecked, e.Name)
			default:
				p.CredentialsWithoutSecret = append(p.CredentialsWithoutSecret, e.Name)
			}
		}
	}
}

// storedSecret asks for every role of cred: one held role is enough, and without one, a role that could
// not be asked leaves the answer open.
func (s *Service) storedSecret(cfg *config.Config, name string, cred config.Credential) storedAnswer {
	if s.secrets == nil {
		return storedUnknown
	}
	roles := cred.Fields
	if !cred.Forward {
		roles = AcceptedRoles(cfg, cred)
	}
	answer := storedNone
	for _, role := range roles {
		var got storedAnswer
		if cred.Type == config.CredentialTypeVault {
			got = s.storedInVault(name, role)
		} else {
			got = s.storedInKeyring(name, role, cred.Forward)
		}
		switch got {
		case storedHeld:
			return storedHeld
		case storedUnknown:
			answer = storedUnknown
		}
	}
	return answer
}

// storedInVault never asks for the passphrase: a locked vault cannot be asked, and neither can the entries
// waiting in it, which are encrypted.
func (s *Service) storedInVault(name, role string) storedAnswer {
	v := s.vault()
	if v == nil {
		return storedNone
	}
	value, found, _, err := v.Get(name, role, nil)
	switch {
	case err != nil:
		return storedUnknown
	case found && value != "":
		return storedHeld
	}
	return storedNone
}

// storedInKeyring follows the resolver: the keyring, then the unencrypted fallback file, which a forward
// credential never reads. The resolver remembers a failed keyring, so a timeout is not waited out per role.
func (s *Service) storedInKeyring(name, role string, forward bool) storedAnswer {
	value, state := s.secrets.StoreValue(secret.WithoutAdoption(context.Background()), name, role)
	if state == secret.StoreHolds && value != "" {
		return storedHeld
	}
	if files, ok := s.secrets.(interface{ Plaintext() *secret.File }); ok && !forward && files.Plaintext() != nil {
		switch _, err := files.Plaintext().Get(name, role); {
		case err == nil:
			return storedHeld
		case !errors.Is(err, secret.ErrNoEntry) && !errors.Is(err, secret.ErrDisabled):
			return storedUnknown
		}
	}
	if state == secret.StoreHolds || state == secret.StoreEmpty {
		return storedNone
	}
	return storedUnknown
}
