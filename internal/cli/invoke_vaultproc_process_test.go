//go:build linux || darwin || windows

package cli

import "testing"

// Calls of the CLI and of an MCP server reach a real provider through a vault process of its own, which the first
// of them opens with the machine key, and a lock ends them all.
func TestCallsInAVaultProcessOfItsOwn(t *testing.T) {
	for name, test := range map[string]func(*testing.T){
		"opened by a call": TestKeptUnlockedVaultOpensForCLIAndMCP,
		"locked":           TestVaultLockKeepsAKeptVaultLocked,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(invokeInVaultEnv, "1")
			invokeInVaultProcess = true
			t.Cleanup(func() { invokeInVaultProcess = false })
			test(t)
		})
	}
}
