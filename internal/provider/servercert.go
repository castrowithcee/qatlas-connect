package provider

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// serverCertificateTimeout bounds a whole ReadServerCertificate.
const serverCertificateTimeout = 10 * time.Second

// CertificateFinding says what a person can do about the certificate of a server.
type CertificateFinding int

const (
	// CertificateUnread: no certificate could be read, so nothing is known about it.
	CertificateUnread CertificateFinding = iota
	// CertificateNotOwnDevice: the address is not only private, or is the provider's own. The server was not
	// asked.
	CertificateNotOwnDevice
	// CertificateTrusted: the certificate is trusted already; the connection failed for another reason.
	CertificateTrusted
	CertificateExpired
	CertificateNotYetValid
	// CertificateWrongName: the certificate does not name the address.
	CertificateWrongName
	// CertificateUnusable: the certificate would be refused even if it were trusted.
	CertificateUnusable
	// CertificateUnknown: the certificate is fine but for nobody trusting it yet. Only a person can.
	CertificateUnknown
)

// ServerCertificateRequest is the server to read a certificate of.
type ServerCertificateRequest struct {
	// BaseURL is the address of the service to ask, its base URL or a further one in any form of
	// config.AddressForm; ProviderURL is the preset base URL of its provider, "" for none.
	BaseURL, ProviderURL string
	// Trusted is the PEM text of the certificates the service trusts already.
	Trusted string
	// Lookup resolves a host; nil is the system's resolver.
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
}

// ServerCertificate is the certificate a server shows, itself alone and never its chain, as PEM text that
// config.ParseCACertificates takes. It is untrusted input. PEM is empty for CertificateUnread and
// CertificateNotOwnDevice.
type ServerCertificate struct {
	Finding CertificateFinding
	PEM     string
	// For CertificateTrusted only: TrustedWithout says that the server is trusted without the service's
	// certificates too, Unneeded that one of them takes no part in trusting it.
	TrustedWithout, Unneeded bool
	// Fits has bit i set when certificate i of the service alone makes the server trusted.
	Fits uint16
}

// ReadServerCertificate reads the certificate of an own device and says what stands in the way of trusting it.
// It asks only a server whose every address is private, at exactly an address it checked, and never sends a
// secret or a request (see peerCertificates).
func ReadServerCertificate(ctx context.Context, req ServerCertificateRequest) ServerCertificate {
	ctx, cancel := context.WithTimeout(ctx, serverCertificateTimeout)
	defer cancel()
	u, err := url.Parse(req.BaseURL)
	if err != nil || config.AddressForm(u.Scheme).Port() == 0 || u.Hostname() == "" {
		return ServerCertificate{}
	}
	if preset, err := url.Parse(req.ProviderURL); err == nil && preset.Host != "" && hostOf(preset) == hostOf(u) {
		return ServerCertificate{Finding: CertificateNotOwnDevice}
	}
	addrs, finding := privateAddrs(ctx, u, req.Lookup)
	if len(addrs) == 0 {
		return ServerCertificate{Finding: finding}
	}
	for _, addr := range addrs {
		if shown, err := peerCertificates(ctx, config.AddressForm(u.Scheme), u.Hostname(), addr); err == nil && len(shown) > 0 {
			return judge(shown, u.Hostname(), req.Trusted)
		}
	}
	return ServerCertificate{}
}

// hostOf is the host of u in one spelling.
func hostOf(u *url.URL) string { return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".") }

// privateAddrs resolves the host of u once. Without an address, the finding says why: one of them is not
// private, or the host has none.
func privateAddrs(ctx context.Context, u *url.URL,
	lookup func(context.Context, string) ([]netip.Addr, error)) ([]netip.AddrPort, CertificateFinding) {
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	_, text, err := net.SplitHostPort(endpointOf(u))
	if err != nil {
		return nil, CertificateUnread
	}
	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		return nil, CertificateUnread
	}
	found, err := lookup(ctx, u.Hostname())
	if err != nil {
		return nil, CertificateUnread
	}
	addrs := make([]netip.AddrPort, len(found))
	for i, addr := range found {
		addr = addr.Unmap()
		if !privateAddr(addr) {
			return nil, CertificateNotOwnDevice
		}
		addrs[i] = netip.AddrPortFrom(addr, uint16(port))
	}
	return addrs, CertificateUnread
}

// sharedAddrs is the address space networks such as a private VPN use besides the private ones (RFC 6598).
var sharedAddrs = netip.MustParsePrefix("100.64.0.0/10")

// privateAddr reports whether addr, already unmapped, is loopback, private, link-local or shared. Every other
// address is not, the unspecified, multicast and IPv4-embedding IPv6 ones included.
func privateAddr(addr netip.Addr) bool {
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || sharedAddrs.Contains(addr)
}

// judge says what stands in the way of trusting the first of shown, the server's own certificate, for host.
// It verifies as a client of a secret of an encrypted vault does, first with what is trusted already and last
// with the certificate itself added.
func judge(shown []*x509.Certificate, host, trusted string) ServerCertificate {
	leaf := shown[0]
	text := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw}))
	parsed, err := config.ParseCACertificates(text)
	if err != nil || len(parsed) != 1 {
		return ServerCertificate{}
	}
	// Certificates the service could not use count as none.
	roots, _ := config.ParseCACertificates(trusted)
	pool, err := trustedPool(true, roots)
	if err != nil {
		return ServerCertificate{}
	}
	chain := x509.NewCertPool()
	for _, cert := range shown[1:] {
		chain.AddCert(cert)
	}
	// trustedWith reports whether the leaf is valid for host with certs besides the operating system's.
	trustedWith := func(certs ...*x509.Certificate) bool {
		pool, err := trustedPool(true, certs)
		if err != nil {
			return false
		}
		_, err = leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: pool, Intermediates: chain})
		return err == nil
	}
	verify := func() error {
		_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Roots: pool, Intermediates: chain})
		return err
	}
	found := ServerCertificate{PEM: text}
	now := time.Now()
	switch {
	case verify() == nil:
		found.Finding = CertificateTrusted
		found.TrustedWithout = trustedWith()
		for i, cert := range roots {
			if trustedWith(cert) {
				found.Fits |= 1 << i
			} else {
				found.Unneeded = true
			}
		}
	case now.After(leaf.NotAfter):
		found.Finding = CertificateExpired
	case now.Before(leaf.NotBefore):
		found.Finding = CertificateNotYetValid
	case leaf.VerifyHostname(host) != nil:
		found.Finding = CertificateWrongName
	default:
		pool.AddCert(leaf)
		found.Finding = CertificateUnknown
		if verify() != nil {
			found.Finding = CertificateUnusable
		}
	}
	return found
}
