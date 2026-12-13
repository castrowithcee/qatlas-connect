package tui

import (
	"reflect"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// sharedRegistries holds one registry per register function. Building the GitHub registry takes
// milliseconds and every model build asked for one. The registries are only read afterwards, so no test may
// register anything on one it got here.
var sharedRegistries sync.Map

func targetsRegistry(t *testing.T, register func(*capability.Registry) error) *capability.Registry {
	t.Helper()
	// A named function has one code pointer; a closure would share it across different captures.
	build, _ := sharedRegistries.LoadOrStore(reflect.ValueOf(register).Pointer(), sync.OnceValues(func() (*capability.Registry, error) {
		reg := capability.NewRegistry()
		return reg, register(reg)
	}))
	reg, err := build.(func() (*capability.Registry, error))()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
