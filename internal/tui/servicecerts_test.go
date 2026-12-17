package tui

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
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
	press(t, m, "f2")
	cfg, err := store.Load()
	if err != nil || m.fail != "" {
		t.Fatalf("Load() = %v, editor reported %q", err, m.fail)
	}
	if got := cfg.Services["wiki"]; got.BaseURL != "https://wiki.example.invalid/next" || got.CACertificates != certs {
		t.Errorf("saved service = %+v, want the new base url and the certificates kept", got)
	}
}
