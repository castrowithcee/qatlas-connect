package config

import (
	"runtime"
	"sync/atomic"
)

var vaultProxyGOOS atomic.Pointer[string]

// VaultProxyApplies reports whether this operating system has the proxy settings of the vault: a call with a
// secret of the vault then uses the proxy of the environment only where they allow it.
func VaultProxyApplies() bool {
	goos := runtime.GOOS
	if test := vaultProxyGOOS.Load(); test != nil {
		goos = *test
	}
	return goos == "darwin" || goos == "windows"
}

// SetVaultProxyGOOSForTest makes VaultProxyApplies answer for goos until restore is called.
func SetVaultProxyGOOSForTest(goos string) (restore func()) {
	before := vaultProxyGOOS.Swap(&goos)
	return func() { vaultProxyGOOS.Store(before) }
}
