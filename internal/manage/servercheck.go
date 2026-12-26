package manage

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The own device: where a service fails at its secure connection, CheckServer reads the certificate its
// server shows and says what a person can do about it. Only for provider.CertificateUnknown is there a
// question, whether this is the person's own device, and TrustServer does what a yes to it means. Only a
// surface that asks a person at hand may call it.

// ServerCheck is what CheckServer found about the server of a service. Everything exported is for display.
type ServerCheck struct {
	Finding provider.CertificateFinding
	// Purpose names the address that was asked, "" for the base URL.
	Purpose string
	// Address is the host, with the port where the address names one, as untrusted text.
	Address string
	// Certificate is what the server shows, zero where none was read.
	Certificate config.CACertificate
	// Trusts says that the service already trusts certificates.
	Trusts bool
	// Changed says that a yes to the question replaces one of them. Without a question, only a service with one
	// address says so, since another may be the one they are for.
	Changed bool
	// For provider.CertificateTrusted only, as provider.ServerCertificate has them.
	TrustedWithout, Unneeded bool

	service string
	unsaved bool
	// trust is the addresses and the extra certificates of the service as they were checked, pem the
	// certificates a yes gives it.
	trust vault.Scope
	pem   string
}

// Unsaved reports whether the service exists only in the draft that was checked. Its yes is ServerCheck.Consent,
// which the draft carries and Service.Agree remembers; that of a saved service is TrustServer.
func (c ServerCheck) Unsaved() bool { return c.unsaved }

// WithServerLookup returns a copy of s that resolves the hosts CheckServer asks through lookup.
func (s *Service) WithServerLookup(lookup func(ctx context.Context, host string) ([]netip.Addr, error)) *Service {
	c := *s
	c.lookup = lookup
	return &c
}

// CheckServer reads the certificate at the base URL of the service behind the saved connection, or behind draft
// where it is not nil. It writes nothing, and reads and sends no secret.
func (s *Service) CheckServer(ctx context.Context, connection string, draft *ConnectionDraft) ServerCheck {
	return s.CheckServerAddress(ctx, connection, draft, "")
}

// CheckServerAddress is CheckServer at the address of the service with that purpose, "" for the base URL. A
// service without that address yields the zero value.
func (s *Service) CheckServerAddress(ctx context.Context, connection string, draft *ConnectionDraft,
	purpose string) ServerCheck {
	cfg, err := s.store.Load()
	var notFound *config.NotFoundError
	if draft != nil && errors.As(err, &notFound) {
		cfg, err = s.store.New(), nil
	}
	if err != nil {
		return ServerCheck{}
	}
	check := ServerCheck{Purpose: purpose, service: cfg.Connections[connection].Service}
	if draft != nil {
		check.service, check.unsaved = draft.Service, draft.NewService
	}
	service, ok := cfg.Services[check.service]
	if check.unsaved {
		service = draft.newService(cfg)
	} else if !ok {
		return ServerCheck{}
	}
	check.trust = trustOf(cfg, service)
	addresses := check.trust.AllAddresses()
	at := slices.IndexFunc(addresses, func(a vault.ServiceAddress) bool { return a.Purpose == purpose })
	if at < 0 {
		return ServerCheck{}
	}
	if u, err := url.Parse(addresses[at].Address); err == nil {
		check.Address = u.Host
	}
	check.Trusts = len(check.trust.CACertificates) > 0
	check.Changed = check.Trusts && len(addresses) == 1
	metadata, _ := cfg.ProviderMetadata(service.Provider)
	request := provider.ServerCertificateRequest{BaseURL: addresses[at].Address,
		ProviderURL: metadata.DefaultBaseURL, Trusted: service.CACertificates, Lookup: s.lookup}
	shown := provider.ReadServerCertificate(ctx, request)
	check.Finding, check.pem = shown.Finding, shown.PEM
	if shown.Finding == provider.CertificateUnknown {
		check.pem = s.neededElsewhere(ctx, check.trust, at, request) + shown.PEM
		kept := config.CACertificateDigests(check.pem)
		check.Changed = slices.ContainsFunc(check.trust.CACertificates,
			func(digest string) bool { return !slices.Contains(kept, digest) })
	}
	check.TrustedWithout, check.Unneeded = shown.TrustedWithout, shown.Unneeded
	if described, err := config.DescribeCACertificates(shown.PEM); err == nil && len(described) == 1 {
		check.Certificate = described[0]
	}
	return check
}

// Consent is a yes to the question about c, as Service.Agree and ConnectionDraft.Consent take it. It names no
// connection, and is zero where there was no question.
func (c ServerCheck) Consent() CertificateConsent {
	if c.Finding != provider.CertificateUnknown {
		return CertificateConsent{}
	}
	certs, err := config.DescribeCACertificates(c.pem)
	if err != nil {
		return CertificateConsent{}
	}
	consent := CertificateConsent{Address: c.Address, Certificates: certs, trust: c.trust, pem: c.pem}
	if len(c.trust.Addresses) > 0 {
		// The certificates count for every address of the service, not only for the one that was asked.
		consent.Address = approval.AddressesText(c.trust)
	}
	consent.trust.CACertificates = config.CACertificateDigests(c.pem)
	consent.trust = consent.trust.Normalized()
	return consent
}

// ServerTrusted is the outcome of TrustServer. The surface approves with ApproveConsented, from Before and
// Consent, the connections the person agreed to.
type ServerTrusted struct {
	ServiceCertsSaved
	Before  ApprovalSnapshot
	Consent CertificateConsent
}

// TrustServer saves, for a yes to the question about check, exactly the certificate it showed at its service in
// cfg, loaded at rev, in place of any the service holds, but for those a person agreed to and another address of it may need. A service that no
// longer is what the question was about, and a file that changed since rev, are refused with config.ErrConflict
// and nothing is written. The server is not asked again.
func (s *Service) TrustServer(proof AdminProof, cfg *config.Config, rev config.Revision,
	check ServerCheck) (ServerTrusted, error) {
	if err := demandProof(s.vault(), proof); err != nil {
		return ServerTrusted{}, err
	}
	service, ok := cfg.Services[check.service]
	if check.Finding != provider.CertificateUnknown || check.unsaved || !ok ||
		!sameTrust(trustOf(cfg, service), check.trust) {
		return ServerTrusted{}, fmt.Errorf("service %s is not what the question was about: %w", check.service,
			config.ErrConflict)
	}
	v := s.vault()
	res := ServerTrusted{Before: SnapshotApprovals(v, cfg)}
	var err error
	if res.ServiceCertsSaved, err = s.SetServiceCertificates(proof, cfg, rev, check.service, check.pem); err != nil {
		return ServerTrusted{}, err
	}
	res.Consent = CertificateConsentFor(v, cfg, res.Config, check.service)
	s.agree(res.Consent)
	return res, nil
}

// neededElsewhere returns the PEM text of the certificates of trust that an address of it other than the one at
// index at may need: each that makes a server there trusted, and all of them where such a server could not be
// judged. The question shows none of them, so one no person agreed to is left out, and its address is asked for
// its own. asked is the request that read the certificate shown.
func (s *Service) neededElsewhere(ctx context.Context, trust vault.Scope, at int,
	asked provider.ServerCertificateRequest) string {
	others := slices.Delete(trust.AllAddresses(), at, at+1)
	stored, _ := config.ParseCACertificates(asked.Trusted)
	agreed := s.agreedCertificates(trust)
	if len(agreed) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, certificateCheckTimeout)
	defer cancel()
	var needed uint16
	for _, other := range others {
		if other.Address == "" {
			continue
		}
		asked.BaseURL = other.Address
		switch shown := provider.ReadServerCertificate(ctx, asked); shown.Finding {
		case provider.CertificateTrusted:
			if !shown.TrustedWithout {
				needed |= shown.Fits
			}
		case provider.CertificateUnread, provider.CertificateNotOwnDevice:
			needed = ^uint16(0)
		}
	}
	var kept strings.Builder
	for i, cert := range stored {
		if needed&(1<<i) != 0 && agreed[config.CACertificateDigests(certificatePEM(cert))[0]] {
			kept.WriteString(certificatePEM(cert))
		}
	}
	return kept.String()
}

func certificatePEM(cert *x509.Certificate) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
}

// agreedCertificates are the digests of the extra certificates a person agreed to for exactly the addresses of
// trust, by an approval the vault holds or in this process.
func (s *Service) agreedCertificates(trust vault.Scope) map[string]bool {
	agreed := map[string]bool{}
	for _, digest := range s.agreed.at(trust) {
		agreed[digest] = true
	}
	if v := s.vault(); v != nil {
		// A vault that cannot be read confirms nothing.
		approvals, _ := v.Approvals()
		for _, approved := range approvals {
			if approved.Scope.SameAddresses(trust) {
				for _, digest := range approved.Scope.CACertificates {
					agreed[digest] = true
				}
			}
		}
	}
	return agreed
}
