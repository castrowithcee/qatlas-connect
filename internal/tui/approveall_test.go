package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

const approveAllPassphrase = "correct horse battery staple"

// approveAllScene is an editor on the Approvals list after edit changed a configuration whose connections were
// all approved.
func approveAllScene(t *testing.T, edit func(cfg *config.Config)) (*Model, string, *vault.Vault) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, v := newApprovalFixture(t, dir, approveAllPassphrase)
	if _, _, err := approval.Approve(context.Background(), cfg, v, nil); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
	edit(cfg)
	mustNoError(t, store.Save(cfg))
	m := openApprovalModel(t, store, dir)
	if _, err := m.secrets.Vault().Unlock(approveAllPassphrase); err != nil {
		t.Fatal(err)
	}
	openSectionByName(t, m, sectionApprovals)
	return m, dir, v
}

func moveWiki(t *testing.T, cfg *config.Config, address string) {
	t.Helper()
	service := cfg.Services["wiki"]
	service.BaseURL = address
	mustNoError(t, cfg.SetService("wiki", service))
}

func approveAllLines(m *Model) []string {
	var lines []string
	for _, line := range m.approveAllAsk().details {
		lines = append(lines, line.Text)
	}
	return lines
}

func addVaultConnection(t *testing.T, cfg *config.Config, name, service string) {
	t.Helper()
	mustNoError(t, cfg.SetConnection(name, config.Connection{
		Service: service, Credential: "reader", Effects: []config.Effect{config.EffectRead},
	}))
}

func TestApproveAllNamesNewAddresses(t *testing.T) {
	const moved = "https://moved.example.invalid"
	cases := []struct {
		name string
		edit func(t *testing.T, cfg *config.Config)
		want []string
	}{
		{"changed address of two connections", func(t *testing.T, cfg *config.Config) {
			moveWiki(t, cfg, moved)
			addVaultConnection(t, cfg, "second", "wiki")
		}, []string{"new address " + moved + ", gets secrets from: personal (before: https://wiki.example.invalid), second"}},
		{"new connection to a new address", func(t *testing.T, cfg *config.Config) {
			mustNoError(t, cfg.SetService("other", config.Service{Provider: "bookstack", BaseURL: moved}))
			addVaultConnection(t, cfg, "second", "other")
		}, []string{"new address " + moved + ", gets secrets from: second"}},
		{"renamed by hand with a new address", func(t *testing.T, cfg *config.Config) {
			connection := cfg.Connections["personal"]
			mustNoError(t, cfg.DeleteConnection("personal"))
			mustNoError(t, cfg.SetConnection("main", connection))
			moveWiki(t, cfg, moved)
		}, []string{"new address " + moved + ", gets secrets from: main"}},
		{"no new address", func(t *testing.T, cfg *config.Config) {
			addVaultConnection(t, cfg, "second", "wiki")
		}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, _, _ := approveAllScene(t, func(cfg *config.Config) { c.edit(t, cfg) })
			press(t, m, "Y")
			var got []string
			for _, line := range approveAllLines(m) {
				if strings.Contains(line, "address") {
					got = append(got, line)
				}
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("addresses = %q, want %q", got, c.want)
			}
		})
	}
}

func TestApproveAllSaysTheAddressInGerman(t *testing.T) {
	m, _, _ := approveAllScene(t, func(cfg *config.Config) { moveWiki(t, cfg, "https://moved.example.invalid") })
	useLanguage(t, i18n.German)
	press(t, m, "Y")
	want := "neue Adresse https://moved.example.invalid, erhält Secrets von: personal (vorher: https://wiki.example.invalid)"
	if got := approveAllLines(m); len(got) != 1 || got[0] != want {
		t.Errorf("lines = %q, want %q", got, want)
	}
}

// Two addresses that look the same once masked stand apart, and neither shows its credentials or steers the
// terminal.
func TestApproveAllKeepsMaskedAddressesApart(t *testing.T) {
	origin := func(password string) string {
		return "https://user:" + password + "@wiki.example.invalid/\x1b[2J\u202e"
	}
	change := func(name, origin string) approval.Change {
		return approval.Change{Connection: name, New: true, After: vault.Scope{Origin: origin}}
	}
	m, _, _ := newModel(t)
	m.approveAllShown = approveAllState{addresses: []newAddress{
		{origin: origin(canaryApprovalUser), changes: []approval.Change{change("one", origin(canaryApprovalUser))}},
		{origin: origin(canaryApprovalPass), changes: []approval.Change{change("two", origin(canaryApprovalPass))}},
	}}
	lines := approveAllLines(m)
	if len(lines) != 2 || !strings.HasSuffix(lines[0], ": one") || !strings.HasSuffix(lines[1], ": two") {
		t.Fatalf("lines = %q, want one for each address", lines)
	}
	if text := strings.Join(lines, "\n"); strings.ContainsAny(text, "\x1b\u202e") || strings.Contains(text, "canary") {
		t.Errorf("lines are not safe to show: %q", text)
	}
}

// The raw address decides, so two services that differ only in a masked part are two addresses.
func TestApproveAllGroupsByTheRawAddress(t *testing.T) {
	m, _, _ := approveAllScene(t, func(cfg *config.Config) {
		for _, name := range []string{"one", "two"} {
			mustNoError(t, cfg.SetService(name, config.Service{
				Provider: "bookstack", BaseURL: "https://moved.example.invalid/api?token=canary-" + name}))
			addVaultConnection(t, cfg, "to-"+name, name)
		}
	})
	press(t, m, "Y")
	lines := approveAllLines(m)
	if len(lines) != 2 || strings.Contains(strings.Join(lines, "\n"), "canary") {
		t.Errorf("lines = %q, want one masked line for each address", lines)
	}
}

// The yes covers only what the question showed: approvals that changed in the vault meanwhile stop it.
func TestApproveAllApprovesOnlyWhatItShowed(t *testing.T) {
	m, dir, v := approveAllScene(t, func(cfg *config.Config) { addVaultConnection(t, cfg, "second", "wiki") })
	press(t, m, "Y")
	if got := approveAllLines(m); len(got) != 0 {
		t.Fatalf("lines = %q, want none for a known address", got)
	}
	// Without the approval of personal the address is no longer a known one.
	if _, _, err := approval.Revoke(context.Background(), v, []string{"personal"}); err != nil {
		t.Fatalf("Revoke() = %v", err)
	}
	press(t, m, "y")
	unlockAfterChange(t, m)
	if m.fail != tr(tApproveAllMoved) {
		t.Errorf("fail = %q, want that the approvals changed", m.fail)
	}
	for _, name := range []string{"personal", "second"} {
		if isApproved(t, dir, approveAllPassphrase, m.cfg, name) {
			t.Errorf("%s was approved without its address in the question", name)
		}
	}
	press(t, m, "Y")
	if got := approveAllLines(m); len(got) != 1 {
		t.Fatalf("lines = %q, want the address", got)
	}
	pump(t, m, "y")
	if !isApproved(t, dir, approveAllPassphrase, m.cfg, "second") {
		t.Errorf("the yes did not approve: fail %q", m.fail)
	}
}

func unlockAfterChange(t *testing.T, m *Model) {
	t.Helper()
	typeText(t, m, approveAllPassphrase)
	pump(t, m, "enter")
}
