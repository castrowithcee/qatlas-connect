package config

// IdentifierRoles returns the roles provider declares as plain user identifiers (see SecretRole.Identifier).
func (c *Config) IdentifierRoles(provider string) []string {
	metadata, _ := c.ProviderMetadata(provider)
	var roles []string
	for _, role := range metadata.SecretRoles {
		if role.Identifier {
			roles = append(roles, role.Name)
		}
	}
	return roles
}
