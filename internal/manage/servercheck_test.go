package manage

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// checkWorld is a service over a configuration with the service "wiki" at address.
func checkWorld(t *testing.T, address string) (*Service, *config.Config, config.Revision) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.yaml"), browseCatalog{})
	cfg := store.New()
	cfg.Services["wiki"] = config.Service{Provider: "wiki", BaseURL: address}
	cfg.Credentials["reader"] = config.Credential{Type: config.CredentialTypeKeyring, Provider: "wiki"}
	cfg.Connections["personal"] = config.Connection{Service: "wiki", Credential: "reader"}
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}
	svc := New(store, nil, connlog.SurfaceTUI, nil)
	cfg, rev, err := svc.Load()
	if err != nil {
		t.Fatal(err)
	}
	return svc, cfg, rev
}

// A yes writes the shown certificate only where the service is still what the question was about.
func TestTrustServerRefusesAnotherService(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	svc, cfg, rev := checkWorld(t, server.URL)
	check := svc.CheckServer(t.Context(), "personal", nil)
	if check.Finding != provider.CertificateUnknown || check.Changed || check.Unsaved() ||
		check.Address != strings.TrimPrefix(server.URL, "https://") {
		t.Fatalf("check = %+v", check)
	}
	// The shown certificate counts only with a finding a person was asked about.
	expired := check
	expired.Finding = provider.CertificateExpired
	trusting := cfg.Clone()
	trusting.Services["wiki"] = config.Service{Provider: "wiki", BaseURL: server.URL, CACertificates: selfSignedPEM(t, "other")}
	moved := cfg.Clone()
	moved.Services["wiki"] = config.Service{Provider: "wiki", BaseURL: "https://127.0.0.2"}
	for name, tt := range map[string]struct {
		cfg   *config.Config
		rev   config.Revision
		check ServerCheck
	}{
		"moved": {moved, rev, check}, "trusts another": {trusting, rev, check}, "gone": {config.New(), rev, check},
		"file changed": {cfg, "stale", check}, "never asked": {cfg, rev, expired}, "nothing": {cfg, rev, ServerCheck{}},
	} {
		if _, err := svc.TrustServer(grantedProof(t), tt.cfg, tt.rev, tt.check); !errors.Is(err, config.ErrConflict) {
			t.Errorf("%s: %v, want a conflict", name, err)
		}
	}
	if now, _, err := svc.Load(); err != nil || now.Services["wiki"].CACertificates != "" {
		t.Fatalf("a refused yes wrote %+v, %v", now.Services["wiki"], err)
	}
	saved, err := svc.TrustServer(grantedProof(t), cfg, rev, check)
	if err != nil || saved.Config.Services["wiki"].CACertificates != check.pem {
		t.Fatalf("TrustServer() = %+v, %v", saved, err)
	}
	if again := svc.CheckServer(t.Context(), "personal", nil); again.Finding != provider.CertificateTrusted || !again.Changed {
		t.Errorf("after the yes: %+v, want the certificate trusted", again)
	}
}

// A draft is checked as it stands, saved or not, and a host is resolved by the given lookup.
func TestCheckServerOfADraft(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	svc, _, _ := checkWorld(t, "https://203.0.113.7")
	port := server.URL[strings.LastIndex(server.URL, ":"):]
	svc = svc.WithServerLookup(func(_ context.Context, host string) ([]netip.Addr, error) {
		if host == "example.com" {
			host = "127.0.0.1"
		}
		addr, err := netip.ParseAddr(host)
		return []netip.Addr{addr}, err
	})
	draft := &ConnectionDraft{Provider: "wiki", NewService: true, Service: "nas", BaseURL: "https://example.com" + port}
	check := svc.CheckServer(t.Context(), "", draft)
	if check.Finding != provider.CertificateUnknown || !check.Unsaved() || check.Certificate.SHA256 == "" {
		t.Fatalf("new service: %+v", check)
	}
	draft.Consent = check.Consent()
	if again := svc.CheckServer(t.Context(), "", draft); again.Finding != provider.CertificateTrusted {
		t.Errorf("new service after the yes: %+v", again)
	}
	if saved := svc.CheckServer(t.Context(), "", &ConnectionDraft{Provider: "wiki", Service: "wiki"}); saved.Unsaved() ||
		saved.Finding != provider.CertificateNotOwnDevice || saved.Consent().pem != "" {
		t.Errorf("saved service: %+v", saved)
	}
}

// Only the terminal editor asks a person at hand, so no other surface reaches a yes: not the command line,
// not MCP, not the browser.
func TestOnlyTheEditorTrustsAServer(t *testing.T) {
	calls := regexp.MustCompile(`\.(TrustServer|CheckServer|CheckServerAddress|Agree|ApproveConsented|ApproveSaved|CertificateConsentFor)\(`)
	seen := false
	err := fs.WalkDir(os.DirFS(".."), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		data, err := os.ReadFile(filepath.Join("..", p))
		if err != nil || !calls.Match(data) {
			return err
		}
		if p == "manage/servercheck.go" { // TrustServer itself
			return nil
		}
		if strings.HasPrefix(p, "tui/") {
			seen = true
			return nil
		}
		t.Errorf("internal/%s answers for a person", p)
		return nil
	})
	if err != nil || !seen {
		t.Errorf("walk = %v, the editor found %v", err, seen)
	}
}
