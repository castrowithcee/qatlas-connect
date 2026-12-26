package vaultproc

import (
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// RequestSettings are the settings of the vault that decide how the requests of the call are sent, as they were when
// the call took its secrets (see Take). Before that, and where the system has none, they are empty, which allows
// nothing.
func (s *CallSecrets) RequestSettings() vault.Settings { return s.settings }

// requestSettings reads what RequestSettings returns. Every call reads them, so a change counts from the next one on.
func requestSettings(vaultDir string, key *kitvault.Key) vault.Settings {
	if !config.VaultProxyApplies() {
		return vault.Settings{}
	}
	settings, _ := vault.ReadSettings(vaultDir, key) // with an error come the safe settings
	return settings
}
