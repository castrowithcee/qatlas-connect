package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// The question "is this your own device?", asked where a connection failed because nobody trusts the
// certificate of its server yet. The core reads and judges the certificate (manage.Service.CheckServer); a
// command does so off the event loop, right after the read that failed.

// deviceQuestion is the open question.
type deviceQuestion struct {
	check manage.ServerCheck
	// screen is where it was asked; anywhere else nothing it does goes on.
	screen screen
	// since is when it opened (see deviceSettle).
	since time.Time
	// details shows the certificate itself.
	details bool
	// retry repeats what failed, after a yes; cancelled runs after any other answer.
	retry     func() tea.Cmd
	cancelled func()
}

// deviceSettle is how long the question takes no yes after it opened. It opens on its own when the server has
// answered, so a key pressed for the screen below could otherwise answer it. Tests set it to 0.
var deviceSettle = 700 * time.Millisecond

// askDevice opens the question where check needs one, and reports whether it did. While the person types, the
// letters are no answer, so it stays closed and the note about the server stands instead.
func (m *Model) askDevice(check manage.ServerCheck, retry func() tea.Cmd, cancelled func()) bool {
	if check.Finding != provider.CertificateUnknown || m.typing() || m.commandLine() != nil {
		return false
	}
	m.device = &deviceQuestion{check: check, since: time.Now(), screen: m.screen, retry: retry, cancelled: cancelled}
	return true
}

func (m *Model) deviceAsk() ask {
	d := m.device
	address := m.logText(d.check.Address)
	q := ask{title: tDeviceTitle, question: tr(tDeviceQuestion), consequence: tr(tDeviceExplained, address),
		keep: actNo, answers: append(yesNo("{yes} yes, my device", "{no}/{back} cancel"),
			kittui.Answer{Action: actInfo, Label: hintLabelID("{info} details")})}
	if d.check.Changed {
		q.question = tr(tDeviceChangedQuestion, address)
		q.consequence = tr(tDeviceChangedExplained, address)
	}
	if d.details {
		cert := d.check.Certificate
		q.details = []kittui.DialogLine{{Text: tr(tCertTrustIssuer, m.logText(cert.Issuer), certsDay(cert))},
			{Text: "SHA-256 " + cert.SHA256}}
	}
	return q
}

// answerDevice trusts the device for a yes, shows the certificate, or leaves everything as it is.
func (m *Model) answerDevice(act action) tea.Cmd {
	d := m.device
	if act == actInfo {
		d.details = !d.details
		return nil
	}
	if act == actYes && time.Since(d.since) < deviceSettle {
		return nil
	}
	m.device = nil
	if act == actYes {
		return m.requireAdmin(func() tea.Cmd { return m.trustDevice(d) })
	}
	m.say(tr(tDeviceCancelled))
	d.cancelled()
	return nil
}

// trustDevice saves the shown certificate, approves the connections open only for it and repeats what failed.
// For a service the guided setup has not saved yet, the setup keeps the answer until it saves.
func (m *Model) trustDevice(d *deviceQuestion) tea.Cmd {
	if d.check.Unsaved() {
		if m.wizard != nil {
			m.wizard.agreed = d.check.Consent()
			m.svc.Agree(m.wizard.agreed)
		}
		return d.retry()
	}
	saved, err := m.svc.TrustServer(m.cfg, m.rev, d.check)
	if err != nil {
		if !m.conflicted(err) {
			m.fail = m.redactor.Apply(err.Error())
		} else if m.rev != staleRevision {
			m.fail = tr(tDeviceConflict)
		}
		return nil
	}
	m.adoptSaved(saved.Config)
	m.done(tr(tDeviceSaved, m.logText(d.check.Address)))
	m.addWarning(saved.Warning)
	next := func() tea.Cmd {
		if m.screen != d.screen {
			return nil
		}
		toast, warning := m.toast, m.warning
		cmd := d.retry()
		m.toast, m.warning = toast, warning
		return cmd
	}
	sweep := m.approveConsented(saved.Before, saved.Consent)
	if sweep == nil {
		return next()
	}
	return func() tea.Msg {
		msg, _ := sweep().(approvalSweepMsg)
		msg.next = next
		return msg
	}
}

// serverNote says why a secure connection failed and what to do next, "" where nothing is known about the
// server at all.
func (m *Model) serverNote(check manage.ServerCheck) string {
	address, cert := m.logText(check.Address), check.Certificate
	day := func(t time.Time) string { return t.Local().Format("2006-01-02") }
	switch check.Finding {
	case provider.CertificateNotOwnDevice:
		return tr(tDeviceNotOwn, address)
	case provider.CertificateExpired:
		return tr(tDeviceExpired, address, day(cert.NotAfter))
	case provider.CertificateNotYetValid:
		return tr(tDeviceNotYetValid, address, day(cert.NotBefore))
	case provider.CertificateWrongName:
		if len(cert.Names) == 0 {
			return tr(tDeviceNoName, address, address)
		}
		note := tr(tDeviceWrongName, address, m.logText(strings.Join(cert.Names, ", ")))
		if check.Changed {
			note = tr(tDeviceChangedNote, address) + " " + note
		}
		return note
	case provider.CertificateUnusable:
		return tr(tDeviceUnusable, address)
	case provider.CertificateUnknown:
		return tr(tDeviceUnknown, address)
	}
	if address == "" {
		return ""
	}
	return tr(tDeviceUnread, address)
}
