package cli

import (
	"fmt"
	"path/filepath"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// conformanceVault is the directory of the vault the harnesses of a run share while callsInVault is set, and
// conformanceConfigs counts their configurations in it.
var (
	conformanceVault   string
	conformanceConfigs atomic.Int32
)

// useVault gives the harness a core that lets the vault process of conformanceVault run its calls.
func (h *conformanceHarness) useVault(registry *capability.Registry, cfg *config.Config, redactor *redact.Redactor) error {
	cfg.Credentials["credential"] = config.Credential{Type: config.CredentialTypeVault}
	path := filepath.Join(conformanceVault, fmt.Sprintf("harness-%d.yaml", conformanceConfigs.Add(1)))
	vaultFixtures.Store(path, vaultFixture{registry: registry, cfg: cfg})
	secrets, err := secret.New(conformanceVault, redactor)
	if err != nil {
		return err
	}
	h.core = application.New(registry, cfg, secrets, redactor)
	h.core.DelegateInvokes(path)
	return nil
}
