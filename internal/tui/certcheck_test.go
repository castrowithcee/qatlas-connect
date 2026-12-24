package tui

import (
	"crypto/x509"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/manage/managetest"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The outcome of encrypting names the addresses checked, and every connection left open with its reason and
// next step.
func TestCertificateCheckNotes(t *testing.T) {
	notes := strings.Join(certificateCheckNotes([]manage.CertificateCheck{
		{Address: "device.test", Connections: []string{"a"}, Verdict: manage.CertificatesFit},
		{Address: "other.test", Connections: []string{"b"}, Verdict: manage.CertificatesExpired},
		{Address: "203.0.113.7", Connections: []string{"c"}, Verdict: manage.CertificatesPublicAddress},
	}), ". ")
	want := "checked the certificate at device.test. " +
		"b stays open (other.test): the certificate of the device has expired. Next: test the connection. " +
		"c stays open (203.0.113.7): the address is not only in your own network. Next: check it under Approvals"
	if notes != want {
		t.Errorf("notes = %q, want %q", notes, want)
	}
}

// Encrypting from the editor approves a device that shows the stored certificate and names its address, and
// leaves any other connection open, in both languages and with printable characters only.
func TestApproveOnEncryptWithACertificate(t *testing.T) {
	device := newOwnDevice(t, nil)
	for name, tt := range map[string]struct {
		lang     i18n.Lang
		address  string
		approved bool
		want     string
	}{
		"fits": {i18n.German, device.URL, true, "Zertifikat geprüft bei 127.0.0.1:"},
		"plain": {i18n.German, "http://a%c2%9b31mred%e2%80%ae.invalid", false,
			"personal bleibt offen (a?31mred?.invalid): Die Adresse verwendet http"},
		"public": {i18n.English, "https://203.0.113.7", false, "personal stays open (203.0.113.7)"},
	} {
		t.Run(name, func(t *testing.T) {
			useLanguage(t, tt.lang)
			dir := filepath.Join(t.TempDir(), "qconnect")
			store, cfg, v := newApprovalFixture(t, dir, certTrustPassphrase)
			service := cfg.Services["wiki"]
			service.BaseURL, service.CACertificates = tt.address, device.pem()
			mustNoError(t, cfg.SetService("wiki", service))
			mustNoError(t, store.Save(cfg))
			got := approveOnEncrypt(managetest.Proof(t), store, v)
			if !strings.Contains(got, tt.want) || strings.ContainsAny(got, "\u009b\u202e") ||
				isApproved(t, dir, certTrustPassphrase, cfg, "personal") != tt.approved {
				t.Errorf("approveOnEncrypt() = %q, want %q and approved %v", got, tt.want, tt.approved)
			}
		})
	}
}

// Testing a connection that waits for approval reads the certificate its server shows: it leads to the
// question, and after a yes the message names the approval that is still due.
func TestConnectionTestOfAnOpenConnectionAsksAboutTheDevice(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, devicePEM(t, "private-ca"))
	v := vault.New(w.dir)
	if _, err := v.Unlock(certTrustPassphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Revoke(v, []string{"personal"}); err != nil {
		t.Fatal(err)
	}
	pump(t, w.m, "t")
	if text := askedText(w.m); w.m.device == nil || !strings.Contains(text, "Is this your own device?") {
		t.Fatalf("no question: fail %q, asked %q", w.m.fail, text)
	}
	pump(t, w.m, "y")
	cfg, approved := w.saved(t)
	if cfg.Services["wiki"].CACertificates != device.pem() || approved || device.requests.Load() != 0 {
		t.Fatalf("after yes: approved %v, %d requests, certificates %q", approved, device.requests.Load(),
			cfg.Services["wiki"].CACertificates)
	}
	if want := tr(tCertCheckOnlyApproval, "personal"); w.m.fail != want {
		t.Errorf("fail = %q, want %q", w.m.fail, want)
	}
}

// Where no yes can help, the same test says what stands in the way of the certificate.
func TestConnectionTestOfAnOpenConnectionNamesTheCertificateProblem(t *testing.T) {
	device := newOwnDevice(t, func(c *x509.Certificate) { c.NotAfter = time.Now().Add(-time.Minute) })
	w := deviceWorld(t, device.URL, device.pem())
	v := vault.New(w.dir)
	if _, err := v.Unlock(certTrustPassphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Revoke(v, []string{"personal"}); err != nil {
		t.Fatal(err)
	}
	pump(t, w.m, "t")
	if w.m.device != nil || !strings.Contains(w.m.fail, "Renew it on the device") {
		t.Errorf("question %v, fail %q", w.m.device, w.m.fail)
	}
}

// A trusted server with a stored certificate that has to go first is not reported as matching.
func TestConnectionTestNamesACertificateThatHasToGo(t *testing.T) {
	for name, check := range map[textID]manage.ServerCheck{
		tCertCheckOnlyApproval:   {Finding: provider.CertificateTrusted},
		tCertCheckRemoveUnneeded: {Finding: provider.CertificateTrusted, TrustedWithout: true, Unneeded: true},
		tCertCheckRemoveOther:    {Finding: provider.CertificateTrusted, Unneeded: true},
	} {
		for lang, want := range map[i18n.Lang]map[textID]string{
			i18n.English: {tCertCheckOnlyApproval: "The certificate matches", tCertCheckRemoveUnneeded: "extra certificate is not needed",
				tCertCheckRemoveOther: "does not belong to this device"},
			i18n.German: {tCertCheckOnlyApproval: "Das Zertifikat passt", tCertCheckRemoveUnneeded: "überflüssig",
				tCertCheckRemoveOther: "gehört nicht zu diesem Gerät"},
		} {
			useLanguage(t, lang)
			m := &Model{testName: "personal", redactor: &redact.Redactor{}}
			m.failTest(testDoneMsg{err: "approval required", servers: serverFindings{{check: check}}})
			if !strings.Contains(m.fail, want[name]) || !strings.Contains(m.fail, "personal") {
				t.Errorf("%s %s: fail = %q", lang, name, m.fail)
			}
		}
	}
}

// A certificate beside the one of the device is named as such by the test of a connection that waits.
func TestConnectionTestOfAnOpenConnectionWithACertificateBeside(t *testing.T) {
	device := newOwnDevice(t, nil)
	w := deviceWorld(t, device.URL, device.pem()+devicePEM(t, "private-ca"))
	v := vault.New(w.dir)
	if _, err := v.Unlock(certTrustPassphrase); err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Revoke(v, []string{"personal"}); err != nil {
		t.Fatal(err)
	}
	pump(t, w.m, "t")
	if want := tr(tCertCheckRemoveOther, "personal"); w.m.device != nil || w.m.fail != want {
		t.Errorf("question %v, fail %q, want %q", w.m.device, w.m.fail, want)
	}
}
