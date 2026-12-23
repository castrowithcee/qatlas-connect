package config

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// MaxCACertificatesSize bounds the PEM text of a service's CA certificates, and MaxCACertificates their
// number: enough for a private CA chain.
const (
	MaxCACertificatesSize = 64 << 10
	MaxCACertificates     = 16
)

// maxCertificateName is how many characters of a certificate's name a person is shown, and
// maxCertificateNames how many of the addresses it names.
const (
	maxCertificateName  = 200
	maxCertificateNames = 10
)

// CACertificate describes one CA certificate of a service for a person. Subject and Issuer are the names
// the certificate carries, Names the first addresses it is valid for, all made printable (see printable);
// SHA256 is the hex digest of its DER encoding, the value an approval binds.
type CACertificate struct {
	Subject, Issuer     string
	Names               []string
	NotBefore, NotAfter time.Time
	SHA256              string
}

// validateEndpoint checks what reaches and trusts the addresses of service name: its base URL, generically
// and by its provider, its further addresses, and its CA certificates.
func (c *Config) validateEndpoint(name string, s Service, metadata ProviderMetadata, metaOK bool,
	report func(Problem)) {
	if metadata.NoBaseURL {
		if s.BaseURL != "" {
			report(problem(SectionServices, name, "base_url", CodeInvalidBaseURL,
				"must be absent: the provider uses only the addresses under addresses"))
		}
	} else if err := validateBaseURL(c.ServiceBaseURL(s)); err != nil {
		report(problem(SectionServices, name, "base_url", CodeInvalidBaseURL, "%v", err))
	} else if metaOK && metadata.ValidateBaseURL != nil {
		// The generic check above already ensured a well-formed http(s) URL; this second, provider-owned
		// check catches a base URL that its own client would still refuse, such as a GitHub host without
		// /api/v3, before the first call instead of at it.
		if err := metadata.ValidateBaseURL(c.ServiceBaseURL(s)); err != nil {
			report(problem(SectionServices, name, "base_url", CodeInvalidBaseURL, "%v", err).because(err))
		}
	}
	if metaOK {
		s.validateAddresses(name, metadata, report)
	}
	if _, err := ParseCACertificates(s.CACertificates); err != nil {
		report(problem(SectionServices, name, "ca_certificates", CodeInvalidCACertificates, "%v", err))
	}
}

// ParseCACertificates reads the CA certificates of a service: nothing but PEM blocks of type CERTIFICATE,
// separated by whitespace, within MaxCACertificatesSize and MaxCACertificates. Empty text holds none. The
// text is untrusted: an error names the rule it breaks, never what it holds.
func ParseCACertificates(text string) ([]*x509.Certificate, error) {
	data := []byte(text)
	switch {
	case len(data) > MaxCACertificatesSize:
		return nil, fmt.Errorf("are larger than %d KiB", MaxCACertificatesSize>>10)
	case bytes.Contains(data, []byte("PRIVATE KEY")):
		return nil, errors.New("hold a private key; only certificates belong here")
	case bytes.Count(data, []byte("-----BEGIN ")) > MaxCACertificates:
		return nil, fmt.Errorf("hold more than %d certificates", MaxCACertificates)
	}
	var certs []*x509.Certificate
	for rest := bytes.TrimSpace(data); len(rest) > 0; rest = bytes.TrimSpace(rest) {
		// pem.Decode skips text before a block and blocks it cannot read, so each block must start the rest.
		if !bytes.HasPrefix(rest, []byte("-----BEGIN ")) {
			return nil, errors.New("hold text outside a PEM certificate block")
		}
		var block *pem.Block
		block, rest = pem.Decode(rest)
		switch {
		case block == nil:
			return nil, errors.New("hold a PEM block that cannot be read")
		case block.Type != "CERTIFICATE" || len(block.Headers) > 0:
			return nil, errors.New("hold a PEM block that is not a certificate")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, errors.New("hold a certificate that cannot be read")
		}
		certs = append(certs, cert)
	}
	if strings.Count(text, "-----BEGIN ") != len(certs) {
		return nil, errors.New("hold a PEM block that cannot be read")
	}
	return certs, nil
}

// DescribeCACertificates describes the CA certificates of a service in the order the text holds them.
func DescribeCACertificates(text string) ([]CACertificate, error) {
	certs, err := ParseCACertificates(text)
	if err != nil {
		return nil, err
	}
	out := make([]CACertificate, len(certs))
	for i, cert := range certs {
		out[i] = CACertificate{Subject: printable(cert.Subject.String()), Issuer: printable(cert.Issuer.String()),
			Names: certificateNames(cert), NotBefore: cert.NotBefore, NotAfter: cert.NotAfter, SHA256: certificateDigest(cert)}
	}
	return out, nil
}

// CACertificateDigests returns the SHA-256 digest of every CA certificate text holds, the form an approval
// binds them in. Text that does not parse yields one digest of the whole text, so it never matches an
// approval given for certificates.
func CACertificateDigests(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	certs, err := ParseCACertificates(text)
	if err != nil {
		sum := sha256.Sum256([]byte(text))
		return []string{"unreadable:" + hex.EncodeToString(sum[:])}
	}
	digests := make([]string, len(certs))
	for i, cert := range certs {
		digests[i] = certificateDigest(cert)
	}
	return digests
}

func certificateNames(cert *x509.Certificate) []string {
	var names []string
	for _, name := range cert.DNSNames {
		names = append(names, printable(name))
	}
	for _, ip := range cert.IPAddresses {
		names = append(names, ip.String())
	}
	return names[:min(len(names), maxCertificateNames)]
}

func certificateDigest(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// printable replaces every character of s but printable ones and the plain space, such as control,
// direction and zero-width characters, which a certificate may carry in its names, and cuts a name longer than
// maxCertificateName.
func printable(s string) string {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > maxCertificateName {
		return string(runes[:maxCertificateName-1]) + "…"
	}
	return s
}
