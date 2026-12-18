package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// A provider with a German name shows it in German and its English name otherwise; a search reads both.
func TestProviderNameFollowsTheLanguage(t *testing.T) {
	both := config.ProviderMetadata{ID: "x", Name: "Example name", NameDE: "Beispielname"}
	plain := config.ProviderMetadata{ID: "y", Name: "Plain"}
	useLanguage(t, i18n.English)
	if got := providerNameOf(both); got != "Example name" {
		t.Errorf("English name = %q", got)
	}
	useLanguage(t, i18n.German)
	if got := providerNameOf(both); got != "Beispielname" {
		t.Errorf("German name = %q", got)
	}
	if got := providerNameOf(plain); got != "Plain" {
		t.Errorf("a provider without a German name = %q", got)
	}
	if search := providerSearch(both); !strings.Contains(search, "Example name") || !strings.Contains(search, "Beispielname") {
		t.Errorf("search text = %q", search)
	}
}
