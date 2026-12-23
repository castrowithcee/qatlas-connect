package manage

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// certificateCheckTimeout bounds a whole CheckCertificates.
const certificateCheckTimeout = 15 * time.Second

// CertificateVerdict says whether the extra certificates of a service may be approved without asking, and if
// not, why.
type CertificateVerdict int

const (
	// CertificatesUnread: the server's certificate could not be read, so nothing is known. It is the zero
	// value, so that nothing passes by default.
	CertificatesUnread CertificateVerdict = iota
	// CertificatesFit: an own device shows a certificate that is valid through exactly the stored ones.
	CertificatesFit
	// CertificatesOther: the stored certificates are not those the server's certificate is valid through.
	CertificatesOther
	CertificatesExpired
	CertificatesNotYetValid
	CertificatesWrongName
	CertificatesUnusable
	// CertificatesPublicAddress: the address is not only private, or is the provider's own.
	CertificatesPublicAddress
	// CertificatesNotNeeded: the server is trusted without the stored certificates.
	CertificatesNotNeeded
	// CertificatesPlainHTTP: the address uses http, which checks no certificate.
	CertificatesPlainHTTP
)

// CertificateCheck is the check of one address with its extra certificates.
type CertificateCheck struct {
	// Address is the host, with the port where the address names one, with only printable characters.
	Address string
	// Connections are the open connections the check decides on, sorted.
	Connections []string
	Verdict     CertificateVerdict
}

// Passed reports whether the connections of c may be approved.
func (c CertificateCheck) Passed() bool { return c.Verdict == CertificatesFit }

// HeldByCertificates names the connections of checks that did not pass.
func HeldByCertificates(checks []CertificateCheck) map[string]bool {
	held := map[string]bool{}
	for _, check := range checks {
		if !check.Passed() {
			for _, name := range check.Connections {
				held[name] = true
			}
		}
	}
	return held
}

// certificateSubject is one service whose extra certificates CheckCertificates judges. Services of a provider
// that agree in all of it count as one; first is the position of the first check of its addresses.
type certificateSubject struct {
	providerID, certificates string
	addresses                []vault.ServiceAddress
	first                    int
}

// CheckCertificates asks, for every connection of open that would trust extra certificates nobody confirmed,
// the servers behind all addresses of its service for their certificates and judges the stored ones against
// them, with one check per address. It reads and sends no secret and no request, and goes through no proxy (see
// provider.ReadServerCertificate). The addresses are asked at once, within one time limit. It judges cfg as
// given, which open was found in: whatever approves afterwards must approve that same cfg.
func CheckCertificates(ctx context.Context, cfg *config.Config, open []approval.Change) []CertificateCheck {
	subjects, checks := certificateSubjects(cfg, open)
	ctx, cancel := context.WithTimeout(ctx, certificateCheckTimeout)
	defer cancel()
	shown := make([]provider.ServerCertificate, len(checks))
	var wait sync.WaitGroup
	for _, subject := range subjects {
		metadata, _ := cfg.ProviderMetadata(subject.providerID)
		for i, address := range subject.addresses {
			wait.Go(func() {
				shown[subject.first+i] = provider.ReadServerCertificate(ctx, provider.ServerCertificateRequest{
					BaseURL: address.Address, ProviderURL: metadata.DefaultBaseURL, Trusted: subject.certificates})
			})
		}
	}
	wait.Wait()
	for _, subject := range subjects {
		last := subject.first + len(subject.addresses)
		for i, verdict := range certificateVerdicts(shown[subject.first:last], subject.certificates) {
			if check := &checks[subject.first+i]; check.Verdict != CertificatesPlainHTTP {
				check.Verdict = verdict
			}
		}
	}
	return checks
}

// certificateSubjects collects what CheckCertificates judges, with a check without a verdict for every address.
func certificateSubjects(cfg *config.Config, open []approval.Change) ([]certificateSubject, []CertificateCheck) {
	var subjects []certificateSubject
	var checks []CertificateCheck
	index := map[[3]string]int{}
	for _, change := range open {
		if !change.UnconfirmedCertificates || len(change.After.CACertificates) == 0 {
			continue
		}
		service := cfg.Services[cfg.Connections[change.Connection].Service]
		trust := trustOf(cfg, service)
		key := [3]string{service.Provider, trust.AddressKey(), service.CACertificates}
		at, ok := index[key]
		if !ok {
			at = len(subjects)
			index[key] = at
			subject := certificateSubject{providerID: service.Provider, certificates: service.CACertificates,
				first: len(checks)}
			for _, address := range trust.AllAddresses() {
				// A provider without a base URL leaves the first one empty; without any address the check stays, unread.
				if address.Address != "" || len(trust.Addresses) == 0 {
					subject.addresses = append(subject.addresses, address)
					checks = append(checks, checkOf(address.Address))
				}
			}
			subjects = append(subjects, subject)
		}
		for i := range subjects[at].addresses {
			check := &checks[subjects[at].first+i]
			check.Connections = append(check.Connections, change.Connection)
		}
	}
	for i := range checks {
		slices.Sort(checks[i].Connections)
	}
	return subjects, checks
}

// checkOf is the check of address before its server was asked.
func checkOf(address string) CertificateCheck {
	check := CertificateCheck{}
	if u, err := url.Parse(address); err == nil {
		check.Address = approval.Printable(u.Host)
		if u.Scheme == "http" {
			check.Verdict = CertificatesPlainHTTP
		}
	}
	return check
}

// certificateVerdicts are the verdicts on what the servers at all addresses of one service showed, judged
// against its stored certificates. The certificates count for every address, so each of them must be the one a
// server of the service needs; a server that needs none does no harm beside one that does.
func certificateVerdicts(shown []provider.ServerCertificate, stored string) []CertificateVerdict {
	certificates, _ := config.ParseCACertificates(stored)
	var fits uint16
	trusted := CertificatesNotNeeded
	for _, s := range shown {
		if s.Finding == provider.CertificateTrusted && !s.TrustedWithout {
			fits |= s.Fits
			trusted = CertificatesFit
		}
	}
	if trusted == CertificatesFit && fits != uint16(1<<len(certificates)-1) {
		trusted = CertificatesOther
	}
	verdicts := make([]CertificateVerdict, len(shown))
	for i, s := range shown {
		if verdicts[i] = certificateVerdict(s.Finding); verdicts[i] == CertificatesFit {
			verdicts[i] = trusted
		}
	}
	return verdicts
}

// certificateVerdict is the verdict on one server alone, CertificatesFit for one that is trusted.
func certificateVerdict(finding provider.CertificateFinding) CertificateVerdict {
	switch finding {
	case provider.CertificateTrusted:
		return CertificatesFit
	case provider.CertificateUnknown:
		return CertificatesOther
	case provider.CertificateExpired:
		return CertificatesExpired
	case provider.CertificateNotYetValid:
		return CertificatesNotYetValid
	case provider.CertificateWrongName:
		return CertificatesWrongName
	case provider.CertificateUnusable:
		return CertificatesUnusable
	case provider.CertificateNotOwnDevice:
		return CertificatesPublicAddress
	}
	return CertificatesUnread
}

// AsksForAddress reports whether approving change, with the approvals the vault holds, would send a secret to
// an address a person has to confirm: an address of the connection changed, or one of the credentials it
// reads or releases holds no approval for one of them, for the same purpose. Not knowing a credential at all asks
// too: a rename by hand, or approvals that are gone, must not move a secret without a question.
func AsksForAddress(approvals map[string]vault.Approval, change approval.Change) bool {
	if slices.ContainsFunc(change.Fields, approval.FieldChange.IsAddress) {
		return true
	}
	credentials := []string{change.After.Credential}
	for _, forward := range change.After.Forward {
		credentials = append(credentials, forward.Name)
	}
	for _, credential := range credentials {
		approved := map[vault.ServiceAddress]bool{}
		for _, held := range approvals {
			if held.Scope.Credential == credential || slices.ContainsFunc(held.Scope.Forward,
				func(f vault.ForwardSecret) bool { return f.Name == credential }) {
				for _, address := range held.Scope.AllAddresses() {
					approved[address] = true
				}
			}
		}
		if slices.ContainsFunc(change.After.AllAddresses(),
			func(address vault.ServiceAddress) bool { return !approved[address] }) {
			return true
		}
	}
	return false
}

// NeedsApproval reports whether err says that the vault has not approved the connection that asked.
func NeedsApproval(err error) bool { return errors.Is(err, vault.ErrApprovalRequired) }
