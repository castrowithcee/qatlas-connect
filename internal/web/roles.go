package web

import "github.com/castrowithcee/qatlas-connect/internal/config"

// providerRoles are the secret rows of a new credential of provider.
func providerRoles(cfg *config.Config, provider string) []roleField {
	var roles []roleField
	for _, role := range cfg.SecretRolesOf(provider) {
		roles = append(roles, roleFieldOf(cfg, provider, role))
	}
	return roles
}
