package manage

import (
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// CertificateConsent is what one question asks a person about the extra certificates of a service: to trust
// exactly Certificates for exactly the addresses in Address. A surface shows all of it and hands it to
// ApproveConsented only for a yes; Service.Agree remembers a yes for a service without an approved connection.
type CertificateConsent struct {
	// Address is every address of the service as a person may read it (see approval.AddressesText).
	Address      string
	Certificates []config.CACertificate
	// Connections are the connections a yes approves, sorted: those the change opens for nothing but the
	// certificates and the addresses.
	Connections []string
	// Ask says that the question is due: the vault, encrypted and unlocked, would leave a connection of the
	// service open without a yes, one of Connections or the next one saved.
	Ask bool

	// trust is the addresses and the digests of Certificates (see serviceTrust).
	trust vault.Scope
	// pem is the text of Certificates for a service that is not saved yet (see ServerCheck.Consent).
	pem string
}

// CertificateConsentFor is the question that saving changed over saved needs for service: none (no Ask)
// where the change leaves the certificates and the addresses of the service alone or removes the certificates,
// and where v is not encrypted and unlocked, since nothing binds a connection then. It writes nothing.
func CertificateConsentFor(v *vault.Vault, saved, changed *config.Config, service string) CertificateConsent {
	now, was := serviceTrust(changed, service), serviceTrust(saved, service)
	certs, err := config.DescribeCACertificates(changed.Services[service].CACertificates)
	if err != nil || len(certs) == 0 || sameTrust(now, was) {
		return CertificateConsent{}
	}
	consent := CertificateConsent{Address: approval.AddressesText(now), Certificates: certs, trust: now}
	before := SnapshotApprovals(v, saved)
	if !before.ok {
		return consent
	}
	// A failed check, as without any vault, leaves nothing to ask; the save then approves nothing either.
	report, err := approval.Pending(changed, v)
	consent.Ask = err == nil
	for _, c := range report.Open {
		if changed.Connections[c.Connection].Service == service && consent.allows(c, before.report) {
			consent.Connections = append(consent.Connections, c.Connection)
		}
	}
	return consent
}

// ApproveConsented approves, after saved was written, the connections consent names that are open for
// nothing but the certificates and the addresses it shows; before is the snapshot taken right before saving.
// Every other connection the change opened follows ApprovalSweepNewlyOpened.
func ApproveConsented(proof AdminProof, v *vault.Vault, before ApprovalSnapshot, saved *config.Config,
	consent CertificateConsent) ApprovalResult {
	if err := demandProof(v, proof); err != nil {
		return ApprovalResult{ApproveErr: err}
	}
	return approveAfterChange(v, saved,
		approvalRule{before: before, policy: ApprovalSweepNewlyOpened, consent: &consent})

}

// serviceTrust is the part of a scope that says whom the connections of a service trust.
func serviceTrust(cfg *config.Config, name string) vault.Scope {
	service, ok := cfg.Services[name]
	if !ok {
		return vault.Scope{}
	}
	return trustOf(cfg, service)
}

func trustOf(cfg *config.Config, service config.Service) vault.Scope {
	return vault.Scope{Origin: cfg.ServiceBaseURL(service), Addresses: secret.AddressesOf(cfg.ServiceAddresses(service)),
		CACertificates: config.CACertificateDigests(service.CACertificates)}.Normalized()
}

// sameTrust reports whether a and b, both normalized, trust the same extra certificates for the same addresses.
func sameTrust(a, b vault.Scope) bool {
	return a.SameAddresses(b) && slices.Equal(a.CACertificates, b.CACertificates)
}

// covers reports whether the person agreed to what opens the connection of change.
func (c *CertificateConsent) covers(change approval.Change, before approval.Report) bool {
	return c != nil && slices.Contains(c.Connections, change.Connection) && c.allows(change, before)
}

// allows reports whether change trusts exactly the shown certificates for the shown addresses and is open for
// nothing else, neither now nor in before.
func (c *CertificateConsent) allows(change approval.Change, before approval.Report) bool {
	if !sameTrust(change.After, c.trust) {
		return false
	}
	if was, open := OpenChange(before, change.Connection); open && !onlyCertificates(was, false) {
		return false
	}
	return onlyCertificates(change, true)
}

// onlyCertificates reports whether change is a change of an approved connection in its extra certificates and,
// with addresses, the addresses of its service, and in nothing else.
func onlyCertificates(change approval.Change, addresses bool) bool {
	return !change.New && !change.Unnamed() && !slices.ContainsFunc(change.Fields, func(f approval.FieldChange) bool {
		return f.Field != approval.FieldCACertificates && !(addresses && f.IsAddress())
	})
}
