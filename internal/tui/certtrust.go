package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The question whether to trust the certificates of a service, which saving its form asks before anything is
// written. Which connections a yes approves is the core's (manage.CertificateConsentFor and
// manage.ApproveConsented).

// askCertTrust opens the question where saving the open service form needs one, and reports whether it did. A
// form that would not save asks nothing: saving it reports why.
func (m *Model) askCertTrust() bool {
	if m.section != sectionServices || m.wizard != nil {
		return false
	}
	name := m.editing
	if name == "" {
		name = m.entryKey().value()
	}
	candidate := m.cfg.Clone()
	if m.apply(candidate, name) != nil || candidate.ValidateChange() != nil {
		return false
	}
	consent := manage.CertificateConsentFor(m.secrets.Vault(), m.cfg, candidate, name)
	if !consent.Ask {
		return false
	}
	m.clearMessages()
	m.certTrust, m.screen = consent, screenCertTrust
	return true
}

// certTrustAsk is the question: the address, every certificate and the connections a yes approves.
func (m *Model) certTrustAsk() ask {
	c := m.certTrust
	q := ask{
		title:       tCertTrustTitle,
		question:    tr(tCertTrustQuestion, m.logText(c.Address)),
		consequence: tr(tCertTrustConsequence, strings.Join(c.Connections, ", ")),
		answers:     yesNo("{yes} trust", "{no}/{back} cancel"),
		keep:        actNo,
	}
	if len(c.Connections) == 0 {
		q.consequence = tr(tCertTrustConsequenceNext)
	}
	if n := len(c.Certificates); n > 1 {
		q.question = tr(tCertTrustQuestions, n, m.logText(c.Address))
	}
	for _, cert := range c.Certificates {
		q.details = append(q.details,
			kittui.DialogLine{Text: tr(tCertTrustIssuer, cert.Issuer, certsDay(cert))},
			kittui.DialogLine{Text: "SHA-256 " + cert.SHA256})
	}
	return q
}

// answerCertTrust saves the form with what the person agreed to, or goes back to it with nothing written.
func (m *Model) answerCertTrust(act action) tea.Cmd {
	consent := m.certTrust
	m.certTrust, m.screen = manage.CertificateConsent{}, screenForm
	if act != actYes {
		m.say(tr(tCancelled))
		return nil
	}
	// The question may have stood longer than the admin session.
	return m.requireAdmin(func(proof manage.AdminProof) tea.Cmd { return m.commitConsented(proof, &consent) })
}

// approveConsented is autoApprove after a save the person agreed to certificates for.
func (m *Model) approveConsented(proof manage.AdminProof, before manage.ApprovalSnapshot, consent manage.CertificateConsent) tea.Cmd {
	v, cfg := m.secrets.Vault(), m.cfg
	return m.sweep(before, func() manage.ApprovalResult {
		return manage.ApproveConsented(proof, v, before, cfg, consent)
	})
}

func certsDay(c config.CACertificate) string { return c.NotAfter.UTC().Format("2006-01-02") }

// agreeAndApprove remembers the yes of a saved form and approves what it covers.
func (m *Model) agreeAndApprove(proof manage.AdminProof, before manage.ApprovalSnapshot,
	consent manage.CertificateConsent) tea.Cmd {
	if err := m.svc.Agree(proof, consent); err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	return m.approveConsented(proof, before, consent)
}
