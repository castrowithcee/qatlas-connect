package googleanalytics

import (
	"fmt"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// sharedRegistry registers the provider once per test binary. Registering validates every schema, which
// costs far more than the test using the registry. Tests that change the registry or test Register itself
// build their own.
var sharedRegistry = sync.OnceValues(func() (*capability.Registry, error) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		return nil, err
	}
	if err := reg.ValidateProfiles(); err != nil {
		return nil, err
	}
	return reg, nil
})

func registryOf(t *testing.T) *capability.Registry {
	t.Helper()
	reg, err := sharedRegistry()
	if err != nil {
		t.Fatalf("Register() = %v", err)
	}
	return reg
}

var validatedConfigs sync.Map

// validateConfig is cfg.Validate for a configuration that many tests build identically: validation clones the
// provider metadata for every tool and costs more than the test, so an identical configuration is checked once.
func validateConfig(t *testing.T, cfg *config.Config) {
	t.Helper()
	key := fmt.Sprintf("%+v", cfg)
	failure, seen := validatedConfigs.Load(key)
	if !seen {
		failure, _ = validatedConfigs.LoadOrStore(key, cfg.Validate())
	}
	if err, _ := failure.(error); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
}
