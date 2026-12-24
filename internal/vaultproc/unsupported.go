//go:build !linux && !darwin && !windows

package vaultproc

// Supported reports whether a vault process runs on this platform. It does not here.
const Supported = false
