package provider

import (
	"crypto/x509"
	"testing"
)

// A server the operating system trusts anyway is trusted without the service's certificates.
func TestServerCertificateTrustedWithoutTheServices(t *testing.T) {
	cert := deviceCert(t, nil, nil)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	server := newDevice(t, cert)
	original := osRoots
	t.Cleanup(func() { osRoots = original })
	for name, system := range map[string]bool{"known to the system": true, "known to the service only": false} {
		pool := x509.NewCertPool()
		if system {
			pool.AddCert(leaf)
		}
		osRoots = func() (*x509.CertPool, error) { return pool, nil }
		got := ReadServerCertificate(t.Context(), ServerCertificateRequest{BaseURL: server.url, Trusted: certPEM(leaf.Raw)})
		if got.Finding != CertificateTrusted || got.TrustedWithout != system || got.Unneeded {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
