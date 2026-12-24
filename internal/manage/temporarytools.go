package manage

import (
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// dropExpiredTools removes the expired temporary tools of every connection whose approval scope the change from
// before to after alters. A connection the change leaves approved keeps them: dropping one alters the scope too,
// and nobody may be there to approve it.
func (s *Service) dropExpiredTools(before, after *config.Config) {
	for _, change := range config.ChangedConnections(before, after) {
		conn, ok := after.Connections[change.Name]
		if !ok || len(conn.TemporaryTools) == 0 || sameScope(before, after, change.Name) {
			continue
		}
		after.Connections[change.Name] = conn.WithoutExpiredTools(s.requestNow())
	}
}

// sameScope reports whether the connection name has the same approval scope in both configurations.
func sameScope(before, after *config.Config, name string) bool {
	if before == nil {
		return false
	}
	old, err := before.ResolveForApproval(name, "")
	if err != nil {
		return false
	}
	now, err := after.ResolveForApproval(name, "")
	return err == nil && vault.Fingerprint(secret.ScopeOf(old), "") == vault.Fingerprint(secret.ScopeOf(now), "")
}
