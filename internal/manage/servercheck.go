package manage

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The own device: where a service fails at its secure connection, CheckServer reads the certificate its
// server shows and says what a person can do about it. Only for provider.CertificateUnknown is there a
// question, whether this is the person's own device, and TrustServer does what a yes to it means. Only a
// surface that asks a person at hand may call it.

// ServerCheck is what CheckServer found about the server of a service. Everything exported is for display.
type ServerCheck struct {
	Finding provider.CertificateFinding
	// Address is the host, with the port where the address names one, as untrusted text.
	Address string
	// Certificate is what the server shows, zero where none was read.
	Certificate config.CACertificate
	// Changed says that the service already trusts certificates, which the shown one would replace.
	Changed bool
	// For provider.CertificateTrusted only, as provider.ServerCertificate has them.
	TrustedWithout, Unneeded bool

	service  string
	unsaved  bool
	origin   string
	previous []string
	pem      string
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

// CheckServer reads the certificate of the service behind the saved connection, or behind draft where it is
// not nil. It writes nothing, and reads and sends no secret.
func (s *Service) CheckServer(ctx context.Context, connection string, draft *ConnectionDraft) ServerCheck {
	cfg, err := s.store.Load()
	var notFound *config.NotFoundError
	if draft != nil && errors.As(err, &notFound) {
		cfg, err = s.store.New(), nil
	}
	if err != nil {
		return ServerCheck{}
	}
	check := ServerCheck{service: cfg.Connections[connection].Service}
	if draft != nil {
		check.service, check.unsaved = draft.Service, draft.NewService
	}
	service, ok := cfg.Services[check.service]
	if check.unsaved {
		service = draft.newService()
	} else if !ok {
		return ServerCheck{}
	}
	check.origin = cfg.ServiceBaseURL(service)
	if u, err := url.Parse(check.origin); err == nil {
		check.Address = u.Host
	}
	check.previous = config.CACertificateDigests(service.CACertificates)
	check.Changed = len(check.previous) > 0
	metadata, _ := cfg.ProviderMetadata(service.Provider)
	shown := provider.ReadServerCertificate(ctx, provider.ServerCertificateRequest{BaseURL: check.origin,
		ProviderURL: metadata.DefaultBaseURL, Trusted: service.CACertificates, Lookup: s.lookup})
	check.Finding, check.pem = shown.Finding, shown.PEM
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
	return CertificateConsent{Address: c.Address, Certificates: []config.CACertificate{c.Certificate},
		origin: c.origin, digests: config.CACertificateDigests(c.pem), pem: c.pem}
}

// ServerTrusted is the outcome of TrustServer. The surface approves with ApproveConsented, from Before and
// Consent, the connections the person agreed to.
type ServerTrusted struct {
	ServiceCertsSaved
	Before  ApprovalSnapshot
	Consent CertificateConsent
}

// TrustServer saves, for a yes to the question about check, exactly the certificate it showed at its service in
// cfg, loaded at rev, in place of any the service holds. A service that no longer is what the question was
// about, and a file that changed since rev, are refused with config.ErrConflict and nothing is written. The
// server is not asked again.
func (s *Service) TrustServer(cfg *config.Config, rev config.Revision, check ServerCheck) (ServerTrusted, error) {
	service, ok := cfg.Services[check.service]
	if check.Finding != provider.CertificateUnknown || check.unsaved || !ok ||
		cfg.ServiceBaseURL(service) != check.origin ||
		!slices.Equal(config.CACertificateDigests(service.CACertificates), check.previous) {
		return ServerTrusted{}, fmt.Errorf("service %s is not what the question was about: %w", check.service,
			config.ErrConflict)
	}
	v := s.vault()
	res := ServerTrusted{Before: SnapshotApprovals(v, cfg)}
	var err error
	if res.ServiceCertsSaved, err = s.SetServiceCertificates(cfg, rev, check.service, check.pem); err != nil {
		return ServerTrusted{}, err
	}
	res.Consent = CertificateConsentFor(v, cfg, res.Config, check.service)
	s.Agree(res.Consent)
	return res, nil
}
