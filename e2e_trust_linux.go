//go:build e2e

package main

import (
	"crypto/x509"
	"os"
	_ "unsafe" // for go:linkname
)

// Test builds only: a secret of an encrypted vault trusts the operating system's certificates and those of its
// service, never the ones the environment names. A test of a configuration without service certificates needs a
// mock the system trusts, so this stands the certificate named by QATLAS_E2E_OS_CA_FILE in for one of the
// system's. It is not part of a binary built without the e2e tag.
//
//go:linkname osRoots github.com/castrowithcee/qatlas-connect/internal/provider.osRoots
var osRoots func() (*x509.CertPool, error)

func init() {
	path := os.Getenv("QATLAS_E2E_OS_CA_FILE")
	if path == "" {
		return
	}
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return
	}
	system := osRoots
	osRoots = func() (*x509.CertPool, error) {
		pool, err := system()
		if err != nil {
			return nil, err
		}
		pool = pool.Clone()
		pool.AppendCertsFromPEM(pemBytes)
		return pool, nil
	}
}
