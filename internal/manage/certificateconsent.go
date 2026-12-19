package manage

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// CertificateConsent is what one question asks a person about the extra certificates of a service: to trust
// exactly Certificates for exactly Address. A surface shows all of it and hands it to ApproveConsented only
// for a yes; it never outlives the save it was given for.
type CertificateConsent struct {
	// Address is the address of the service as a person may read it.
	Address      string
	Certificates []config.CACertificate
	// Connections are the connections a yes approves, sorted: those the change opens for nothing but the
	// certificates and the address. Without any, there is nothing to approve and nothing to ask.
	Connections []string

	origin  string
	digests []string
}

// CertificateConsentFor is the question that saving changed over saved needs for service: none (no
// Connections) where the change leaves the certificates and the address of the service alone, removes the
// certificates, or opens no connection for them in v, encrypted and unlocked. It writes nothing.
func CertificateConsentFor(v *vault.Vault, saved, changed *config.Config, service string) CertificateConsent {
	now, was := serviceTrust(changed, service), serviceTrust(saved, service)
	certs, err := config.DescribeCACertificates(changed.Services[service].CACertificates)
	if err != nil || len(certs) == 0 || (now.Origin == was.Origin && slices.Equal(now.CACertificates, was.CACertificates)) {
		return CertificateConsent{}
	}
	consent := CertificateConsent{Address: approval.OriginText(now.Origin), Certificates: certs,
		origin: now.Origin, digests: now.CACertificates}
	before := SnapshotApprovals(v, saved)
	if !before.ok {
		return consent
	}
	// A failed check leaves nothing to ask; the save then approves nothing either.
	report, _ := approval.Pending(changed, v)
	for _, c := range report.Open {
		if changed.Connections[c.Connection].Service == service && consent.allows(c, before.report) {
			consent.Connections = append(consent.Connections, c.Connection)
		}
	}
	return consent
}

// ApproveConsented approves, after saved was written, the connections consent names that are open for
// nothing but the certificates and the address it shows; before is the snapshot taken right before saving.
// Every other connection the change opened follows ApprovalSweepNewlyOpened.
func ApproveConsented(ctx context.Context, v *vault.Vault, before ApprovalSnapshot, saved *config.Config,
	consent CertificateConsent) ApprovalResult {
	return approveAfterChange(ctx, v, saved,
		approvalRule{before: before, policy: ApprovalSweepNewlyOpened, consent: &consent})
}

// serviceTrust is the part of a scope that says whom the connections of a service trust.
func serviceTrust(cfg *config.Config, name string) vault.Scope {
	service, ok := cfg.Services[name]
	if !ok {
		return vault.Scope{}
	}
	return vault.Scope{Origin: cfg.ServiceBaseURL(service),
		CACertificates: config.CACertificateDigests(service.CACertificates)}.Normalized()
}

// covers reports whether the person agreed to what opens the connection of change.
func (c *CertificateConsent) covers(change approval.Change, before approval.Report) bool {
	return c != nil && slices.Contains(c.Connections, change.Connection) && c.allows(change, before)
}

// allows reports whether change trusts exactly the shown certificates for the shown address and is open for
// nothing else, neither now nor in before.
func (c *CertificateConsent) allows(change approval.Change, before approval.Report) bool {
	if change.After.Origin != c.origin || !slices.Equal(change.After.CACertificates, c.digests) {
		return false
	}
	if was, open := OpenChange(before, change.Connection); open && !onlyFields(was, approval.FieldCACertificates) {
		return false
	}
	return onlyFields(change, approval.FieldCACertificates, approval.FieldOrigin)
}

// onlyFields reports whether change is a change of an approved connection in nothing but fields.
func onlyFields(change approval.Change, fields ...string) bool {
	return !change.New && !slices.ContainsFunc(change.Fields, func(f approval.FieldChange) bool {
		return !slices.Contains(fields, f.Field)
	})
}
