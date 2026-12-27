package tui

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Saving the service form keeps the CA certificates of the service, which no row edits.
func TestServiceFormKeepsTheCACertificates(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()
	certs := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	m, store, _ := newModel(t)
	addService(t, m, "wiki", "https://wiki.example.invalid")
	service := m.cfg.Services["wiki"]
	service.CACertificates = certs
	m.cfg.Services["wiki"] = service

	press(t, m, "enter")
	for i := 0; i < len(m.fields) && m.fields[m.focus].label != "base url"; i++ {
		press(t, m, "tab")
	}
	typeText(t, m, "/next")
	press(t, m, "ctrl+s")
	cfg, err := store.Load()
	if err != nil || m.fail != "" {
		t.Fatalf("Load() = %v, editor reported %q", err, m.fail)
	}
	if got := cfg.Services["wiki"]; got.BaseURL != "https://wiki.example.invalid/next" || got.CACertificates != certs {
		t.Errorf("saved service = %+v, want the new base url and the certificates kept", got)
	}
}

func certsPEM(t *testing.T) string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// focusCerts opens the form of service name and moves to its certificates row.
func focusCerts(t *testing.T, m *Model) {
	t.Helper()
	press(t, m, "enter")
	for i := 0; i < len(m.fields) && m.fields[m.focus].label != certsLabel; i++ {
		press(t, m, "tab")
	}
	if m.fields[m.focus].label != certsLabel {
		t.Fatal("the service form has no certificates row")
	}
}

// A pasted block, whose line breaks the single-line input turned into spaces, sets the certificates, and the
// save keeps them.
func TestServiceFormSetsPastedCertificates(t *testing.T) {
	certs := certsPEM(t)
	m, store, _ := newModel(t)
	addService(t, m, "wiki", "https://wiki.example.invalid")
	focusCerts(t, m)

	press(t, m, "enter")
	if m.screen != screenCerts {
		t.Fatalf("screen = %v, want the certificates dialog", m.screen)
	}
	m.Update(tea.PasteMsg{Content: strings.ReplaceAll(strings.TrimSpace(certs), "\n", " ")})
	press(t, m, "enter")
	if m.screen != screenForm || m.fail != "" {
		t.Fatalf("screen = %v, fail = %q, want the form without a failure", m.screen, m.fail)
	}
	if got := certsCount(m.certsText()); !strings.Contains(got, "1") {
		t.Errorf("summary = %q, want one certificate", got)
	}
	press(t, m, "ctrl+s")
	cfg, err := store.Load()
	if err != nil || m.fail != "" {
		t.Fatalf("Load() = %v, editor reported %q", err, m.fail)
	}
	if got := cfg.Services["wiki"].CACertificates; got != certs {
		t.Errorf("saved certificates = %q, want %q", got, certs)
	}
}

// Unreadable input names the rule it breaks at the dialog and sets nothing.
func TestServiceFormRefusesInvalidCertificates(t *testing.T) {
	m, _, _ := newModel(t)
	addService(t, m, "wiki", "https://wiki.example.invalid")
	focusCerts(t, m)
	press(t, m, "enter")
	m.Update(tea.PasteMsg{Content: "-----BEGIN " + "PRIVATE KEY----- AAAA -----END " + "PRIVATE KEY-----"})
	press(t, m, "enter")
	if m.screen != screenCerts || !strings.Contains(m.fail, "private key") {
		t.Errorf("screen = %v, fail = %q, want the dialog open with the private key refused", m.screen, m.fail)
	}
	if strings.Contains(m.fail, "AAAA") || m.certsText() != "" {
		t.Errorf("fail = %q, certificates = %q, want no echo and nothing set", m.fail, m.certsText())
	}
}

// A file path loads the certificates, and delete removes them from the form.
func TestServiceFormLoadsAndRemovesCertificates(t *testing.T) {
	certs := certsPEM(t)
	path := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(path, []byte(certs), 0o600); err != nil {
		t.Fatal(err)
	}
	m, store, _ := newModel(t)
	addService(t, m, "wiki", "https://wiki.example.invalid")
	focusCerts(t, m)
	press(t, m, "enter")
	typeText(t, m, path)
	press(t, m, "enter")
	if m.certsText() != certs {
		t.Fatalf("certificates = %q, fail = %q, want the file's text", m.certsText(), m.fail)
	}
	press(t, m, "ctrl+s")

	press(t, m, "enter")
	for i := 0; i < len(m.fields) && m.fields[m.focus].label != certsLabel; i++ {
		press(t, m, "tab")
	}
	if m.fields[m.focus].pem != certs {
		t.Fatal("the form does not show the saved certificates")
	}
	press(t, m, "d")
	press(t, m, "ctrl+s")
	cfg, err := store.Load()
	if err != nil || cfg.Services["wiki"].CACertificates != "" {
		t.Errorf("Load() = %v, certificates = %q, want them removed", err, cfg.Services["wiki"].CACertificates)
	}
}
