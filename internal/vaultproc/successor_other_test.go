//go:build windows

package vaultproc

// runSuccessorHelper runs no successor where these tests start none.
func runSuccessorHelper(helperSpec) int { return 2 }

// runLateHelper updates nothing where a vault process hands nothing over.
func runLateHelper(helperSpec) int { return 2 }
