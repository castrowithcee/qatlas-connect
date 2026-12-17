//go:build !linux

package provider

import "crypto/x509"

// osRoots returns the operating system's certificates. Outside Linux crypto/x509 reads no certificate the
// environment names, so its system pool is the operating system's.
func osRoots() (*x509.CertPool, error) { return x509.SystemCertPool() }

// envRootsSet is false: outside Linux the environment names no certificate crypto/x509 trusts.
func envRootsSet() bool { return false }
