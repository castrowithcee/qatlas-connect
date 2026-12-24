package cli

import (
	"fmt"
	"path/filepath"
	"slices"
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

// useVault gives the harness a core that lets the vault process of conformanceVault run its calls. Only a harness
// of a tool with a secret reference keeps the forward credential, which leaves its calls in the caller.
func (h *conformanceHarness) useVault(registry *capability.Registry, cfg *config.Config, redactor *redact.Redactor) error {
	cfg.Credentials["credential"] = config.Credential{Type: config.CredentialTypeVault}
	if !slices.ContainsFunc(registry.All(), takesSecretRef) {
		for name, connection := range cfg.Connections {
			connection.ForwardSecrets = nil
			cfg.Connections[name] = connection
		}
	}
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

func takesSecretRef(d capability.Descriptor) bool {
	return slices.ContainsFunc(d.Arguments, func(a capability.Argument) bool { return a.SecretRef })
}
