package tui

import "github.com/castrowithcee/qatlas-connect/internal/config"

// credentialProviderField is the provider row of cred, starting at shown. Where cred names no provider
// itself, shown is only derived from its connections, and the row remembers that.
func (m *Model) credentialProviderField(cred config.Credential, shown string) field {
	f := providerField(m.credentialProviders(shown), shown).
		withHint(tr(tFormCredentialProviderHint)).withDetail(tr(tFormCredentialProviderDetail))
	f.derived = cred.Provider == "" && shown != ""
	return f
}

// formCredential is the credential the form describes. stored is the entry it was started from. A provider
// the form only derived from the connections is display and stays out of the configuration.
func (m *Model) formCredential(stored config.Credential) config.Credential {
	provider := m.fieldValue(providerLabel)
	cred := config.Credential{Provider: provider, Type: m.credentialType()}
	if row := m.field(providerLabel); row != nil && row.derived {
		cred.Provider = ""
	}
	// Only an env credential names anything here. A keyring credential carries no values at all, so
	// the file cannot hold a secret even by accident; the core refuses one that does.
	if cred.Type != config.CredentialTypeEnv {
		return cred
	}
	cred.Values = map[string]string{}
	if cred.Provider == "" {
		// The form may have shown fewer roles than the credential accepts.
		for role, v := range stored.Values {
			if m.field(role) == nil {
				cred.Values[role] = v
			}
		}
	}
	for _, role := range m.credentialRoles(provider) {
		if v := m.fieldValue(role); v != "" {
			cred.Values[role] = v
		}
	}
	return cred
}
