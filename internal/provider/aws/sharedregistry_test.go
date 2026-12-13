package aws

import (
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// sharedRegistry registers the provider once per test binary. Registering validates every schema, which
// costs far more than the test using the registry. Tests that change the registry or test Register itself
// build their own.
var sharedRegistry = sync.OnceValues(func() (*capability.Registry, error) {
	reg := capability.NewRegistry()
	if err := Register(reg, "1.2.3"); err != nil {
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
