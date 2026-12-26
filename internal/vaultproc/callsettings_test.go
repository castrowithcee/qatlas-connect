package vaultproc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// A call that takes its secrets only after a handover gets the settings the vault had then, and a process where the
// system has none reads none.
func TestALateCallGetsTheSettingsOfTheHandover(t *testing.T) {
	tv := newTestVault(t)
	settings := vault.DefaultSettings()
	settings.Proxy = "http://proxy.example.invalid:3128"
	done(t, tv.vault.SetSettings(settings))
	for goos, want := range map[string]vault.Settings{"darwin": settings, "linux": {}} {
		t.Run(goos, func(t *testing.T) {
			t.Cleanup(config.SetVaultProxyGOOSForTest(goos))
			s := newSuccession()
			late := boundCall("wiki")
			s.enter(late)
			s.keep(tv.vault.Dir(), tv.key)
			s.handedOver()
			if !s.take(late, nil, "wiki") || late.RequestSettings() != want {
				t.Errorf("settings of the late call = %+v, want %+v", late.RequestSettings(), want)
			}
			if s.settings != (vault.Settings{}) {
				t.Error("the settings stay after the last call that needs them")
			}
		})
	}
}

// Settings that cannot be trusted allow nothing.
func TestUntrustedRequestSettingsAreTheSafeOnes(t *testing.T) {
	t.Cleanup(config.SetVaultProxyGOOSForTest("darwin"))
	tv := newTestVault(t)
	settings := vault.DefaultSettings()
	settings.EnvironmentProxy = true
	done(t, tv.vault.SetSettings(settings))
	if got := requestSettings(tv.vault.Dir(), tv.key); !got.EnvironmentProxy {
		t.Fatalf("settings = %+v, want the stored ones", got)
	}
	done(t, os.WriteFile(filepath.Join(tv.vault.Dir(), "settings.age"), []byte("synthetic-garbage"), 0o600))
	if got := requestSettings(tv.vault.Dir(), tv.key); got != vault.SafeSettings() {
		t.Errorf("settings = %+v, want the safe ones", got)
	}
}
