package provider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/secret"
)

// The operating system's certificates are read from the default places alone: a certificate that
// SSL_CERT_FILE or SSL_CERT_DIR names is not among them, while the same places given as defaults are read.
func TestOSRootsIgnoreTheEnvironment(t *testing.T) {
	server, _ := countingServer(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(file, []byte(serverPEM(server)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", file)
	t.Setenv("SSL_CERT_DIR", dir)
	verify := func(pool *x509.CertPool) error {
		_, err := server.Certificate().Verify(x509.VerifyOptions{Roots: pool})
		return err
	}

	pool, err := loadRoots(osCertFiles, osCertDirs)
	if err != nil {
		t.Fatal(err)
	}
	if verify(pool) == nil {
		t.Error("the operating system's certificates include one the environment names")
	}
	for _, defaults := range [][2][]string{{{file}, nil}, {nil, {dir}}} {
		pool, err := loadRoots(defaults[0], defaults[1])
		if err != nil || verify(pool) != nil {
			t.Errorf("loadRoots(%q, %q) = %v, does not trust the certificate there", defaults[0], defaults[1], err)
		}
	}
}

// trustChildEnv selects TestTrustChild in a copy of this test binary: the trust it sends with.
const trustChildEnv = "QCONNECT_TEST_TRUST_CHILD"

// In a fresh process, which reads SSL_CERT_FILE and SSL_CERT_DIR at its first TLS connection, a request
// with a secret from outside the encrypted vault trusts the certificate they name, as it always did, and one
// with a secret of the encrypted vault does not, and nothing reaches the server: over HTTP and over a TLS
// connection outside HTTP, with the trust taken from the resolved secret and no request bound to it.
func TestEnvironmentCertificatesCountOutsideTheEncryptedVaultOnly(t *testing.T) {
	server, seen := countingServer(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(file, []byte(serverPEM(server)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, variable := range []string{"SSL_CERT_FILE=" + file, "SSL_CERT_DIR=" + dir} {
		for _, mode := range []string{"open", "sealed", "tls-open", "tls-sealed"} {
			before := seen.Load()
			cmd := exec.Command(os.Args[0], "-test.run=^TestTrustChild$", "-test.count=1")
			cmd.Env = append(withoutCertVariables(os.Environ()), trustChildEnv+"="+mode,
				"TRUST_CHILD_URL="+server.URL, variable)
			out, err := cmd.CombinedOutput()
			got := strings.TrimSpace(string(out))
			sealed := strings.HasSuffix(mode, "sealed")
			switch {
			case !sealed && (err != nil || seen.Load() != before+1):
				t.Errorf("%s, %s: %v, %q; want the request to arrive", variable, mode, err, got)
			case sealed && (err == nil || seen.Load() != before || !strings.Contains(got, "SSL_CERT_DIR")):
				t.Errorf("%s, %s: %v, %q; want a refused certificate that names the way out", variable, mode, err, got)
			}
		}
	}
}

func withoutCertVariables(env []string) []string {
	var out []string
	for _, entry := range env {
		if !strings.HasPrefix(entry, "SSL_CERT_FILE=") && !strings.HasPrefix(entry, "SSL_CERT_DIR=") {
			out = append(out, entry)
		}
	}
	return out
}

// TestTrustChild sends one request with the trust trustChildEnv names; it runs only in a copy that
// TestEnvironmentCertificatesCountOutsideTheEncryptedVaultOnly starts.
func TestTrustChild(t *testing.T) {
	mode := os.Getenv(trustChildEnv)
	if mode == "" {
		t.Skip("runs only as a helper process")
	}
	trust := TrustOf(secret.Value{Sealed: strings.HasSuffix(mode, "sealed")})
	target := os.Getenv("TRUST_CHILD_URL")
	var err error
	if strings.HasPrefix(mode, "tls-") {
		err = sendRaw(t.Context(), trust, strings.TrimPrefix(target, "https://"))
	} else {
		err = send(t.Context(), trust, target)
	}
	if err != nil {
		fmt.Println(Transport("read", "the server", TLSError(t.Context(), trust, err)).Message)
		os.Exit(1)
	}
}

// sendRaw writes one request carrying the canary over a TLS connection to addr that TLSConfig configures.
func sendRaw(ctx context.Context, trust Trust, addr string) error {
	dialer := tls.Dialer{Config: TLSConfig(ctx, trust, "127.0.0.1", addr)}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: x\r\nAuthorization: %s\r\nConnection: close\r\n\r\n",
		trustCanary); err != nil {
		return err
	}
	_, err = io.ReadAll(conn)
	return err
}
