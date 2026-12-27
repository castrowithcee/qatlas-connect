package tui

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The proxy rows exist only where the system has the settings, locked or unlocked.
func TestVaultSettingsProxyRowsOnlyWhereTheyApply(t *testing.T) {
	for goos, want := range map[string]bool{"linux": false, "darwin": true, "windows": true} {
		t.Run(goos, func(t *testing.T) {
			t.Cleanup(config.SetVaultProxyGOOSForTest(goos))
			m, _ := unlockedSettingsModel(t)
			openVaultSection(t, m)
			for _, label := range []string{proxyLabel, proxyExceptionsLabel, environmentProxyLabel} {
				if f := m.field(label); (f != nil) != want || want && f.readOnly {
					t.Errorf("row %q = %+v, want present and editable: %v", label, f, want)
				}
			}
		})
	}
}

// The rows save the proxy settings, show a stored password only masked and keep it while the address row is
// left as it is.
func TestVaultSettingsProxyRowsSaveAndMaskThePassword(t *testing.T) {
	t.Cleanup(config.SetVaultProxyGOOSForTest("windows"))
	m, _ := unlockedSettingsModel(t)
	password := strings.Join([]string{"proxy", "canary"}, "-")
	address := "socks5://agent:" + password + "@proxy.invalid:1080"
	current, err := m.secrets.Vault().Settings()
	mustNoError(t, err)
	current.Proxy = address
	mustNoError(t, m.secrets.Vault().SetSettings(current))

	openVaultSection(t, m)
	if got := m.fieldValue(proxyLabel); got != "socks5://agent:xxxxx"+"@proxy.invalid:1080" {
		t.Fatalf("address row = %q, want the password masked", got)
	}
	if strings.Contains(screenOf(m), password) {
		t.Fatal("the screen shows the password")
	}
	focusRole(t, m, proxyExceptionsLabel)
	typeText(t, m, ".intern.invalid")
	press(t, m, "ctrl+s")
	got, err := m.secrets.Vault().Settings()
	mustNoError(t, err)
	if m.fail != "" || got.Proxy != address || got.ProxyExceptions != ".intern.invalid" {
		t.Fatalf("fail %q, exceptions %q, password kept: %v", m.fail, got.ProxyExceptions, got.Proxy == address)
	}

	focusRole(t, m, environmentProxyLabel)
	stepChoice(t, m, 1)
	press(t, m, "ctrl+s")
	if !strings.Contains(m.fail, "exclude each other") || strings.Contains(m.fail, password) {
		t.Fatalf("fail = %q, want the two refused together", m.fail)
	}
}
