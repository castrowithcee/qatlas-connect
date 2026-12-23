package provider

import (
	"crypto/x509"
	"testing"
)

// SystemTrustedDevice is a TLS server on loopback whose certificate the operating system trusts for the rest
// of the test, and that certificate as PEM text. It fails the test if anything but the handshake reaches it.
func SystemTrustedDevice(t *testing.T) (url, certificates string) {
	t.Helper()
	cert := deviceCert(t, nil, nil)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	original := osRoots
	t.Cleanup(func() { osRoots = original })
	osRoots = func() (*x509.CertPool, error) { return pool, nil }
	return newDevice(t, cert).url, certPEM(leaf.Raw)
}
