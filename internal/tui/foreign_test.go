package tui

import (
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

const foreignPassphrase = "correct horse battery staple"

func tickOnce(m *Model) { deliver(m, func() tea.Msg { return vaultTickMsg{} }) }

// writeForeign changes the file the way another program does, behind the editor's back.
func writeForeign(t *testing.T, store *config.Store, name string, effects ...config.Effect) *config.Config {
	t.Helper()
	cfg, err := store.Load()
	mustNoError(t, err)
	mustNoError(t, cfg.SetConnection(name, config.Connection{
		Service: "wiki", Credential: "reader", Effects: effects,
	}))
	mustNoError(t, store.Save(cfg))
	return cfg
}

func foreignFixture(t *testing.T) (*Model, *config.Store, string) {
	t.Helper()
	dir := t.TempDir() + "/qconnect"
	store, _, _ := newApprovalFixture(t, dir, foreignPassphrase)
	return openApprovalDetail(t, dir, foreignPassphrase, store), store, dir
}

func TestForeignConnectionShowsInApprovalsAfterATick(t *testing.T) {
	m, store, _ := foreignFixture(t)
	press(t, m, "esc")
	selectRow(m, "personal")
	writeForeign(t, store, "agent", config.EffectRead)
	tickOnce(m)
	if !slices.Contains(m.names, "agent") {
		t.Fatalf("Approvals lists %v, want the new connection", m.names)
	}
	if at, _ := m.marked(); at != "personal" {
		t.Errorf("marked = %q, want the selection kept", at)
	}
}

func TestApproveOnAStaleStateApprovesNothing(t *testing.T) {
	for name, c := range map[string]struct{ askAgain, all bool }{
		"one": {}, "one after the passphrase": {askAgain: true}, "all": {all: true},
	} {
		t.Run(name, func(t *testing.T) {
			m, store, dir := foreignFixture(t)
			if c.all {
				press(t, m, "esc", "Y")
			}
			if c.askAgain {
				m.endAdminSession()
				press(t, m, "y")
			}
			changed := writeForeign(t, store, "personal", config.EffectRead, config.EffectCreate)
			if c.askAgain {
				typeText(t, m, foreignPassphrase)
				pump(t, m, "enter")
			} else {
				pump(t, m, "y")
			}
			if isApproved(t, dir, foreignPassphrase, changed, "personal") || strings.Contains(m.status, "Approved") {
				t.Fatalf("approved on a stale state, status %q", m.status)
			}
			if !strings.Contains(m.fail, "changed outside this editor") || !strings.Contains(screenOf(m), "create") &&
				!c.all {
				t.Errorf("the new version is not shown, fail %q:\n%s", m.fail, screenOf(m))
			}
			if c.all {
				return
			}
			pump(t, m, "y")
			if !isApproved(t, dir, foreignPassphrase, m.cfg, "personal") {
				t.Errorf("the shown version was not approved: %q", m.fail)
			}
		})
	}
}

func TestForeignChangeKeepsAnOpenForm(t *testing.T) {
	m, store, _ := foreignFixture(t)
	press(t, m, "esc")
	openEntryForm(t, m, sectionConnections, "personal")
	focusField(t, m, descriptionLabel)
	typeText(t, m, "typed")
	input, loaded, rev := m.formState(), m.cfg, m.rev
	writeForeign(t, store, "agent", config.EffectRead)

	tickOnce(m)
	if m.formState() != input || m.cfg != loaded || m.rev != rev || !strings.Contains(m.status, "outside this editor") {
		t.Fatalf("the open form was touched or has no hint, status %q", m.status)
	}
	m.status = "own message"
	tickOnce(m)
	if m.status != "own message" {
		t.Errorf("status = %q, the tick overwrote a message", m.status)
	}

	m.abandon()
	m.screen = screenList
	tickOnce(m)
	if _, ok := m.cfg.Connections["agent"]; !ok || !slices.Contains(m.names, "agent") {
		t.Errorf("not reloaded after leaving the form: %v", m.names)
	}
}

func TestUnreadableForeignFileKeepsTheShownState(t *testing.T) {
	m, store, _ := foreignFixture(t)
	press(t, m, "esc")
	good, err := os.ReadFile(store.Path())
	mustNoError(t, err)
	mustNoError(t, os.WriteFile(store.Path(), []byte("connections: [broken"), 0o600))
	loaded := m.cfg
	tickOnce(m)
	if m.cfg != loaded || !strings.Contains(m.fail, "cannot be read") {
		t.Fatalf("fail = %q, want a message and the old state", m.fail)
	}
	mustNoError(t, os.WriteFile(store.Path(), good, 0o600))
	tickOnce(m)
	if m.fail != "" {
		t.Errorf("fail = %q, want the message gone with the fault", m.fail)
	}
}
