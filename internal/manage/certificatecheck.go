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

// CheckCertificates asks, for every connection of open that would trust extra certificates nobody confirmed,
// the server behind its address for its certificate and judges the stored ones against it. It reads and sends
// no secret and no request, and goes through no proxy (see provider.ReadServerCertificate). The addresses are
// asked at once, within one time limit. It judges cfg as given, which open was found in: whatever approves
// afterwards must approve that same cfg.
func CheckCertificates(ctx context.Context, cfg *config.Config, open []approval.Change) []CertificateCheck {
	type target struct{ providerID, origin, certificates string }
	var targets []target
	var checks []CertificateCheck
	index := map[target]int{}
	for _, change := range open {
		if !change.UnconfirmedCertificates || len(change.After.CACertificates) == 0 {
			continue
		}
		service := cfg.Services[cfg.Connections[change.Connection].Service]
		key := target{service.Provider, cfg.ServiceBaseURL(service), service.CACertificates}
		i, ok := index[key]
		if !ok {
			i = len(checks)
			index[key] = i
			targets = append(targets, key)
			check := CertificateCheck{}
			if u, err := url.Parse(key.origin); err == nil {
				check.Address = approval.Printable(u.Host)
				if u.Scheme == "http" {
					check.Verdict = CertificatesPlainHTTP
				}
			}
			checks = append(checks, check)
		}
		checks[i].Connections = append(checks[i].Connections, change.Connection)
	}

	ctx, cancel := context.WithTimeout(ctx, certificateCheckTimeout)
	defer cancel()
	var wait sync.WaitGroup
	for i, t := range targets {
		slices.Sort(checks[i].Connections)
		if checks[i].Verdict == CertificatesPlainHTTP {
			continue
		}
		metadata, _ := cfg.ProviderMetadata(t.providerID)
		wait.Add(1)
		go func() {
			defer wait.Done()
			checks[i].Verdict = certificateVerdict(provider.ReadServerCertificate(ctx, provider.ServerCertificateRequest{
				BaseURL: t.origin, ProviderURL: metadata.DefaultBaseURL, Trusted: t.certificates}))
		}()
	}
	wait.Wait()
	return checks
}

// certificateVerdict is the verdict on what a server showed, judged against the stored certificates.
func certificateVerdict(shown provider.ServerCertificate) CertificateVerdict {
	switch shown.Finding {
	case provider.CertificateTrusted:
		switch {
		case shown.TrustedWithout:
			return CertificatesNotNeeded
		case shown.Unneeded:
			return CertificatesOther
		}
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
// an address a person has to confirm: the address of the connection changed, or one of the credentials it
// reads or releases holds no approval for that address. Not knowing a credential at all asks too: a rename by
// hand, or approvals that are gone, must not move a secret without a question.
func AsksForAddress(approvals map[string]vault.Approval, change approval.Change) bool {
	if slices.ContainsFunc(change.Fields, func(f approval.FieldChange) bool { return f.Field == approval.FieldOrigin }) {
		return true
	}
	credentials := []string{change.After.Credential}
	for _, forward := range change.After.Forward {
		credentials = append(credentials, forward.Name)
	}
	for _, credential := range credentials {
		approvedThere := false
		for _, approved := range approvals {
			if approved.Scope.Origin == change.After.Origin && (approved.Scope.Credential == credential ||
				slices.ContainsFunc(approved.Scope.Forward,
					func(f vault.ForwardSecret) bool { return f.Name == credential })) {
				approvedThere = true
			}
		}
		if !approvedThere {
			return true
		}
	}
	return false
}

// NeedsApproval reports whether err says that the vault has not approved the connection that asked.
func NeedsApproval(err error) bool { return errors.Is(err, vault.ErrApprovalRequired) }
