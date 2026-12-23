package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

var certCheckReasons = map[manage.CertificateVerdict]textID{
	manage.CertificatesUnread:        tCertCheckUnread,
	manage.CertificatesOther:         tCertCheckOther,
	manage.CertificatesExpired:       tCertCheckExpired,
	manage.CertificatesNotYetValid:   tCertCheckNotYetValid,
	manage.CertificatesWrongName:     tCertCheckWrongName,
	manage.CertificatesUnusable:      tCertCheckUnusable,
	manage.CertificatesPublicAddress: tCertCheckPublicAddress,
	manage.CertificatesNotNeeded:     tCertCheckNotNeeded,
	manage.CertificatesPlainHTTP:     tCertCheckPlainHTTP,
}

// certificateCheckNotes names the addresses whose certificate passed, then every connection left open with
// its reason and next step.
func certificateCheckNotes(checks []manage.CertificateCheck) []string {
	var passed, notes []string
	for _, check := range checks {
		if check.Passed() {
			passed = append(passed, check.Address)
			continue
		}
		next := tCertCheckTest
		switch check.Verdict {
		case manage.CertificatesPublicAddress:
			next = tCertCheckApprovals
		case manage.CertificatesNotNeeded:
			next = tCertCheckRemove
		case manage.CertificatesUnread:
			next = tCertCheckRetry
		case manage.CertificatesPlainHTTP:
			next = tCertCheckUseHTTPS
		}
		for _, name := range check.Connections {
			notes = append(notes, tr(tCertCheckLeftOpen, name, check.Address, tr(certCheckReasons[check.Verdict]), tr(next)))
		}
	}
	if len(passed) > 0 {
		notes = append([]string{tr(tCertCheckPassed, strings.Join(passed, ", "))}, notes...)
	}
	return notes
}

// trustedButOpen says why a connection still waits although its server is trusted: only for the approval, or
// for a stored certificate that has to go first.
func trustedButOpen(check manage.ServerCheck) textID {
	switch {
	case check.TrustedWithout:
		return tCertCheckRemoveUnneeded
	case check.Unneeded:
		return tCertCheckRemoveOther
	}
	return tCertCheckOnlyApproval
}
