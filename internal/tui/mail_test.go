package tui

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/mailtest"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/provider/mail"
)

// A mailbox is set up in the guided setup with the real provider and local servers, and its test says which
// server does not work.
func TestMailboxSetupAndTest(t *testing.T) {
	for name, c := range map[string]struct {
		b    mailtest.Behaviour
		want string
	}{
		"works": {mailtest.Behaviour{}, "accepted the connection"},
		"receive down": {mailtest.Behaviour{DownReceive: true},
			"Server to receive failed: it cannot be reached"},
		"send login": {mailtest.Behaviour{SendPass: "other"},
			"Server to send failed: it does not accept the login"},
	} {
		t.Run(name, func(t *testing.T) {
			settleAtOnce(t)
			servers := mailtest.New(t, c.b)
			m := setUpMailbox(t, servers)
			pump(t, m, "t")
			// The local servers are own devices with their own certificate, which one yes or two cover.
			if m.device == nil {
				t.Fatalf("no question about an own device: test %q %q, fail %q", m.testClass, m.testNote, m.fail)
			}
			for m.device != nil {
				pump(t, m, "y")
			}
			line, _, _ := m.testResult()
			if !strings.Contains(line, c.want) || strings.Contains(line, servers.Password) ||
				strings.Contains(line, "CANARY") {
				t.Errorf("result %q, fail %q, want %q", line, m.fail, c.want)
			}
		})
	}
}

// setUpMailbox runs the guided setup for the pair and leaves the editor on its saved connection.
func setUpMailbox(t *testing.T, servers *mailtest.Servers) *Model {
	t.Helper()
	reg := capability.NewRegistry()
	mustNoError(t, mail.Register(reg))
	dir := filepath.Join(t.TempDir(), "qconnect")
	store := config.NewStore(filepath.Join(dir, "config.yaml"), reg)
	secrets, _ := newResolver(t, dir, nil)
	m, err := buildModel(store, nil, secrets, nil)
	mustNoError(t, err)
	// The test editor resolves only its own stubs; the certificates of the local servers need the real lookup.
	m.svc = m.svc.WithServerLookup(nil)
	m.tester = logged(func(ctx context.Context, connection string) (provider.Class, error) {
		cfg, err := store.Load()
		if err != nil {
			return "", err
		}
		resolved, err := cfg.Resolve(connection, "")
		if err != nil {
			return "", err
		}
		return reg.TestConnection(ctx, resolved, secrets, m.redactor)
	})
	m.screen = screenNav
	press(t, m, "g", "enter")
	press(t, m, "tab")
	typeText(t, m, "post")
	for purpose, address := range servers.Addresses(false) {
		u, err := url.Parse(address)
		mustNoError(t, err)
		enterAddress(t, m, purpose, addrHost, u.Hostname())
		focusField(t, m, addressField(t, m, purpose, addrPort).label)
		clearField(t, m)
		typeText(t, m, u.Port())
	}
	press(t, m, "ctrl+s")
	press(t, m, "tab")
	typeText(t, m, "account")
	focusField(t, m, "username")
	typeText(t, m, "login-name")
	focusField(t, m, "password")
	typeText(t, m, servers.Password)
	focusField(t, m, storageLabel)
	selectChoice(t, m, storageKeyring)
	press(t, m, "ctrl+s")
	openTargetList(t, m)
	addTarget(t, m, "mailbox/box@example.test")
	press(t, m, "ctrl+s")
	press(t, m, "ctrl+s")
	pump(t, m, "ctrl+s")
	cfg, err := store.Load()
	mustNoError(t, err)
	if len(cfg.Connections) != 1 {
		t.Fatalf("step %d, fail %q:\n%s", m.wizard.step, m.fail, shownView(m))
	}
	return m
}
