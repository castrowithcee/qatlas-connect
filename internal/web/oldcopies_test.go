package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Giving the passphrase in the browser deletes the unencrypted vault copies and the next page says so.
func TestAdminApprovalDeletesPlainCopies(t *testing.T) {
	dir := t.TempDir()
	v := vault.New(dir)
	if err := v.Encrypt(syntheticPassphrase); err != nil {
		t.Fatal(err)
	}
	v.Forget()
	v.TakePassphraseProof()
	red := &redact.Redactor{}
	resolver := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, red).WithVault(v, nil)
	store := config.NewStore(filepath.Join(dir, "config.yaml"), bookCatalog{})
	s, err := New(fixedOverview(testOverview()), v, manage.New(store, resolver, connlog.SurfaceWeb, red), resolver,
		red, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	copied := filepath.Join(dir, "backups", "secrets.json-20260101T000000Z-000.bak")
	if err := os.MkdirAll(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}

	cookie, _ := coupleAndApprove(t, s, v)

	if _, err := os.Stat(copied); !os.IsNotExist(err) {
		t.Errorf("the copy: %v, want it gone", err)
	}
	page := s.request(t, http.MethodGet, "/", s.addr, cookie, nil).Body.String()
	if !strings.Contains(page, "Old copies of the vault deleted from backups/: 1.") {
		t.Errorf("the overview does not say what was deleted: %s", page)
	}
}
