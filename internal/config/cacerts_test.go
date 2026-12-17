package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"
)

// testCertPEM returns the certificate of Go's TLS test server as PEM, and its DER encoding.
func testCertPEM(t *testing.T) (string, []byte) {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	raw := server.Certificate().Raw
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})), raw
}

func TestParseCACertificatesAcceptsCertificatesOnly(t *testing.T) {
	cert, _ := testCertPEM(t)
	// The marker is split so no scanner takes this test for a leaked key.
	pasted := "-----BEGIN EC PRIV" + "ATE KEY-----\nbWFya2Vy\n-----END EC PRIV" + "ATE KEY-----\n"
	for _, tt := range []struct {
		name, text, err string
		count           int
	}{
		{"empty", "", "", 0},
		{"blank", " \n\t", "", 0},
		{"one", cert, "", 1},
		{"two with blank lines", "\n" + cert + "\n\n" + cert, "", 2},
		{"private key", cert + pasted, "hold a private key", 0},
		{"other block", strings.ReplaceAll(cert, "CERTIFICATE", "X509 CRL"), "not a certificate", 0},
		{"text before", "note: synthetic-pasted\n" + cert, "text outside", 0},
		{"text after", cert + "synthetic-pasted", "text outside", 0},
		{"unreadable block", "-----BEGIN CERTIFICATE-----\nc3ludGhldGljLXBhc3RlZA==\n-----END CERTIFICATE-----\n",
			"cannot be read", 0},
		{"broken block before a good one", "-----BEGIN CERTIFICATE-----\nsynthetic-pasted\n" + cert,
			"cannot be read", 0},
		{"too many", strings.Repeat(cert, MaxCACertificates+1), "more than 16", 0},
		{"too large", cert + strings.Repeat(" ", MaxCACertificatesSize), "larger than 64 KiB", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			certs, err := ParseCACertificates(tt.text)
			switch {
			case tt.err == "" && (err != nil || len(certs) != tt.count):
				t.Fatalf("ParseCACertificates() = %d, %v, want %d", len(certs), err, tt.count)
			case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
				t.Fatalf("ParseCACertificates() = %v, want an error with %q", err, tt.err)
			case err != nil && (strings.Contains(err.Error(), "synthetic") || strings.Contains(err.Error(), "c3lu") ||
				strings.Contains(err.Error(), "bWFy")):
				t.Fatalf("error %q repeats the input", err)
			}
		})
	}
}

func TestDescribeAndDigestCACertificates(t *testing.T) {
	cert, raw := testCertPEM(t)
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	got, err := DescribeCACertificates(cert)
	if err != nil || len(got) != 1 {
		t.Fatalf("DescribeCACertificates() = %+v, %v", got, err)
	}
	if got[0].SHA256 != digest || !strings.Contains(got[0].Issuer, "Acme Co") || got[0].NotAfter.IsZero() {
		t.Errorf("description = %+v, want issuer, expiry and digest %s", got[0], digest)
	}
	if d := CACertificateDigests(cert); len(d) != 1 || d[0] != digest {
		t.Errorf("CACertificateDigests() = %q, want %q", d, digest)
	}
	if d := CACertificateDigests(""); d != nil {
		t.Errorf("CACertificateDigests() of nothing = %q, want nil", d)
	}
	if _, err := DescribeCACertificates("synthetic"); err == nil {
		t.Error("DescribeCACertificates() accepted text outside a block")
	}
	if got := printable("a\x1bb\nc d\u202ee\u200bf\u2066g"); got != "a?b?c d?e?f?g" {
		t.Errorf("printable() = %q, want control, direction and zero-width characters replaced", got)
	}
}

// The certificates travel with the service in the file and into every connection of it; certificates that
// do not parse lock those connections and are never repeated in the problem.
func TestServiceCertificatesInTheFile(t *testing.T) {
	cert, _ := testCertPEM(t)
	cfg := problemsBase(t)
	gh := cfg.Services["gh"]
	gh.CACertificates = cert
	cfg.Services["gh"] = gh
	data, err := yaml.Marshal(cfg)
	if err != nil || !strings.Contains(string(data), "ca_certificates: |") {
		t.Fatalf("Marshal() = %v, %s, want the certificates as a block", err, data)
	}
	decoded, err := Decode(strings.NewReader(string(data)), filesProviders{testProviders})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := decoded.Resolve("gh", "")
	if err != nil || resolved.CACertificates != cert {
		t.Fatalf("Resolve() = %v, want the certificates of the service", err)
	}

	gh.CACertificates = "synthetic-pasted"
	cfg.Services["gh"] = gh
	var faulty *FaultyConnectionError
	if err := cfg.AdmitFaults(nil); err != nil {
		t.Fatalf("AdmitFaults() = %v, want the fault admitted", err)
	}
	if _, err := cfg.Resolve("gh", ""); !errors.As(err, &faulty) || strings.Contains(err.Error(), "synthetic") {
		t.Errorf("Resolve() = %v, want the connection locked without the text", err)
	}
}
