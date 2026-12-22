package web

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const manyTools = 300

// manyToolsCatalog holds one provider with more tools than any real one.
type manyToolsCatalog struct{}

func (manyToolsCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	metadata := manyToolsCatalog{}.ProviderMetadataAll()[0]
	return metadata, id == metadata.ID
}

func (manyToolsCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	metadata := config.ProviderMetadata{ID: "vast", Name: "Vast", Description: "a synthetic provider with many tools",
		DefaultBaseURL:   "https://vast.example.test",
		SupportedEffects: []config.Effect{config.EffectRead},
		SecretRoles:      []config.SecretRole{{Name: "api-key", Description: "the api key"}}}
	for i := range manyTools {
		metadata.Tools = append(metadata.Tools, config.ToolMetadata{
			ID: fmt.Sprintf("vast.repository-settings.tool-%03d", i), Title: "A tool", Effect: config.EffectRead})
	}
	return []config.ProviderMetadata{metadata}
}

func TestGuidedConnectionSavesEveryToolOfALargeProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := config.NewStore(path, manyToolsCatalog{})
	red := &redact.Redactor{}
	resolver := secret.NewWith(func(string) string { return "" }, secret.NewMemoryStore(), nil, red)
	s, err := New(fixedOverview(testOverview()), nil, manage.New(store, resolver, connlog.SurfaceWeb, red), resolver, red, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	cookie, csrf := coupleAndApprove(t, s, nil)
	form := url.Values{
		"provider": {"vast"}, "service": {newServiceChoice}, "svcname": {"vast-cloud"},
		"svcbaseurl": {"https://vast.example.test"},
		"credential": {newCredentialChoice}, "credname": {"vast-key"}, "credstorage": {"env"},
		"envname_api-key": {"VAST_KEY"}, "connname": {"vast-conn"}, "access": {"tools"},
	}
	for _, tool := range (manyToolsCatalog{}).ProviderMetadataAll()[0].Tools {
		form.Add("tool", tool.ID)
	}
	review := s.request(t, http.MethodGet, "/connections/new/review?"+form.Encode(), s.addr, cookie, nil)
	form.Set("cfgver", extractHiddenValue(t, review.Body.String(), "cfgver"))

	rec := s.postForm(t, "/connections/new/review", s.addr, cookie, "http://"+s.addr, csrf, form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303, body: %s", rec.Code, rec.Body.String())
	}
	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(cfg.Connections["vast-conn"].Tools); got != manyTools {
		t.Fatalf("saved %d tools, want %d", got, manyTools)
	}
}

func TestFormOverTheLimitNamesTheCause(t *testing.T) {
	s, _, _, _ := newConnectionTestServer(t, nil)
	cookie, csrf := coupleAndApprove(t, s, nil)
	form := url.Values{"description": {strings.Repeat("x", maxAdminFormBytes)}}
	for _, path := range []string{"/connections/new/review", "/services/any/certificates", "/admin"} {
		rec := s.postForm(t, path, s.addr, cookie, "http://"+s.addr, csrf, form)
		if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "larger than 1024 KiB") {
			t.Errorf("%s: status = %d, body: %s", path, rec.Code, rec.Body.String())
		}
	}
	if rec := s.postForm(t, "/connections/new/review", s.addr, nil, "http://"+s.addr, csrf, form); rec.Code != http.StatusForbidden {
		t.Errorf("without a session: status = %d, want 403", rec.Code)
	}
}
