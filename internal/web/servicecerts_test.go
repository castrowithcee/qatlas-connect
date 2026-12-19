package web

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
)

func serviceCertsPEM(t *testing.T) string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// The page sets, shows and removes the certificates of a service, and saving never approves: the approved
// connection of the service waits for a person.
func TestServiceCertificatesPageSetsShowsAndRemoves(t *testing.T) {
	s, store, v := newApprovalWebFixture(t)
	cookie, csrf := coupleAndApprove(t, s, v)
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := approval.Approve(t.Context(), cfg, v, []string{"shelf-conn"}); err != nil {
		t.Fatal(err)
	}
	certs := serviceCertsPEM(t)
	path := "/services/shelf-svc/certificates"

	page := s.request(t, http.MethodGet, path, s.addr, cookie, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "None.") {
		t.Fatalf("GET status = %d, body: %s", page.Code, page.Body.String())
	}
	form := url.Values{"cfgver": {extractHiddenValue(t, page.Body.String(), "cfgver")}, "pem": {certs}}
	if rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("set status = %d, body: %s", rec.Code, rec.Body.String())
	}
	cfg, _ = store.Load()
	if got := cfg.Services["shelf-svc"].CACertificates; got != certs {
		t.Fatalf("saved certificates = %q, want %q", got, certs)
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Open) != 1 || !approvalChangeHasField(report.Open[0], approval.FieldCACertificates) {
		t.Fatalf("open = %+v, want shelf-conn waiting for the certificates", report.Open)
	}
	page = s.request(t, http.MethodGet, path, s.addr, cookie, nil)
	body := page.Body.String()
	if !strings.Contains(body, "O=Acme Co") || !strings.Contains(body, "wait for approval: shelf-conn") {
		t.Errorf("page lacks the certificate or the open connection:\n%s", body)
	}

	form = url.Values{"cfgver": {extractHiddenValue(t, body, "cfgver")}, "remove": {"1"}}
	if rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("remove status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if cfg, _ = store.Load(); cfg.Services["shelf-svc"].CACertificates != "" {
		t.Error("the certificates were not removed")
	}
}

// Text that is no certificate is refused at the page without echo, and a stale form or a missing service
// changes nothing.
func TestServiceCertificatesPageRefuses(t *testing.T) {
	s, store, v := newApprovalWebFixture(t)
	cookie, csrf := coupleAndApprove(t, s, v)
	path := "/services/shelf-svc/certificates"
	page := s.request(t, http.MethodGet, path, s.addr, cookie, nil).Body.String()
	cfgver := extractHiddenValue(t, page, "cfgver")

	key := "-----BEGIN " + "PRIVATE KEY-----\nQUJDREVGR0g=\n-----END " + "PRIVATE KEY-----\n"
	rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, url.Values{"cfgver": {cfgver}, "pem": {key}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "private key") ||
		strings.Contains(rec.Body.String(), "QUJDREVGR0g") {
		t.Errorf("private key: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	rec = s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, url.Values{"cfgver": {"stale"}, "pem": {serviceCertsPEM(t)}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), errConfigChanged) {
		t.Errorf("stale form: status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if cfg, _ := store.Load(); cfg.Services["shelf-svc"].CACertificates != "" {
		t.Error("a refused change was saved")
	}
	if rec := s.request(t, http.MethodGet, "/services/none/certificates", s.addr, cookie, nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown service status = %d, want 404", rec.Code)
	}
}

// Without the admin approval of this run the page changes nothing.
func TestServiceCertificatesPageNeedsTheAdminApproval(t *testing.T) {
	s, store, v := newApprovalWebFixture(t)
	cookie, csrf := coupleAndApprove(t, s, nil)
	_ = v
	rec := s.postForm(t, "/services/shelf-svc/certificates", s.addr, cookie, "http://"+s.addr, csrf,
		url.Values{"pem": {serviceCertsPEM(t)}})
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", rec.Code)
	}
	if cfg, _ := store.Load(); cfg.Services["shelf-svc"].CACertificates != "" {
		t.Error("the certificates were saved without the admin approval")
	}
}

// The page takes certificates far larger than any other form, such as two with RSA-4096 keys, with the line
// breaks a browser sends; every other form keeps the small limit.
func TestServiceCertificatesPageTakesLargeCertificates(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatal(err)
	}
	var certs strings.Builder
	for i := range int64(2) {
		template := &x509.Certificate{SerialNumber: big.NewInt(i + 1), Subject: pkix.Name{CommonName: "device",
			Organization: []string{"Home devices"}}, DNSNames: []string{"device.example.test", strings.Repeat("long-name.", 20) + "example.test"},
			NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		certs.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	s, store, v := newApprovalWebFixture(t)
	cookie, csrf := coupleAndApprove(t, s, v)
	path := "/services/shelf-svc/certificates"
	page := s.request(t, http.MethodGet, path, s.addr, cookie, nil).Body.String()
	form := url.Values{"cfgver": {extractHiddenValue(t, page, "cfgver")},
		"pem": {strings.ReplaceAll(certs.String(), "\n", "\r\n")}}
	if len(form.Encode()) < maxAdminFormBytes {
		t.Fatalf("the form has %d bytes; the test would prove nothing", len(form.Encode()))
	}
	if rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form); rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if cfg, _ := store.Load(); cfg.Services["shelf-svc"].CACertificates != certs.String() {
		t.Error("the certificates were not saved as sent")
	}
	form.Set("pem", strings.Repeat("%", maxServiceCertsBytes))
	if rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form); rec.Code != http.StatusForbidden {
		t.Errorf("a body over the limit: status = %d, want 403", rec.Code)
	}
	if rec := s.postForm(t, "/admin", s.addr, cookie, "http://"+s.addr, csrf,
		url.Values{"passphrase": {strings.Repeat("x", maxAdminFormBytes)}}); rec.Code == http.StatusSeeOther {
		t.Errorf("another form takes %d bytes", maxAdminFormBytes)
	}
}
