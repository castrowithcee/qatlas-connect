package web

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

type faultCatalog struct{}

func (faultCatalog) ProviderMetadata(id string) (config.ProviderMetadata, bool) {
	return config.ProviderMetadata{ID: id}, id == "docs"
}

func (faultCatalog) ProviderMetadataAll() []config.ProviderMetadata {
	return []config.ProviderMetadata{{ID: "docs"}}
}

// The overview and the page of a connection name what locks it, and a sound entry reads as before.
func TestFaultsAreNamed(t *testing.T) {
	cfg, err := config.Decode(strings.NewReader(`version: 4
services:
  wiki: {provider: docs, base_url: "https://wiki.example.test"}
credentials:
  key: {type: bogus}
  sound: {type: keyring}
connections:
  locked: {service: wiki, credential: key}
  free: {service: wiki, credential: sound}
`), faultCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	if got := connectionStateText(cfg, "locked", time.Now()); !strings.Contains(got, "faulty") || !strings.Contains(got, "credentials.key") {
		t.Errorf("state = %q", got)
	}
	if got := connectionStateText(cfg, "free", time.Now()); got != "active" {
		t.Errorf("state = %q, want active", got)
	}
	if got := credentialTypeText(cfg, "key"); !strings.HasPrefix(got, "bogus (faulty: ") {
		t.Errorf("type = %q", got)
	}
	if got := faultNotice(cfg, "free", "Saved."); got != "Saved." {
		t.Errorf("notice = %q", got)
	}
}
