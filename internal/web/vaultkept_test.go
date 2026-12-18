package web

import (
	"net/http"
	"strings"
	"testing"
)

// The overview says that the vault is kept unlocked, only while the setting keeps it so; it has no way to
// change the setting.
func TestOverviewShowsAVaultKeptUnlocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	v := encryptedTestVault(t)
	s, cookie, _ := coupledServer(t, v, defaultTestAdminTimeout)
	page := func() string {
		rec := s.request(t, http.MethodGet, "/", s.addr, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("overview status %d", rec.Code)
		}
		return rec.Body.String()
	}
	const notice = "The vault is kept unlocked"
	if strings.Contains(page(), notice) {
		t.Fatalf("the overview says the vault is kept unlocked before the setting is on")
	}
	settings, err := v.Settings()
	if err != nil {
		t.Fatal(err)
	}
	settings.KeepUnlocked = true
	if err := v.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	body := page()
	if !strings.Contains(body, notice) || strings.Contains(strings.ToLower(body), "keep-unlocked") {
		t.Fatalf("the overview does not show the state, or offers the setting")
	}
}
