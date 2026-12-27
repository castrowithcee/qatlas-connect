package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage/managetest"
)

// writeStates starts each kind of work quitting waits for and returns how it ends, failures included.
var writeStates = map[string]func(*testing.T, *Model) (finish func()){
	"secret write": func(t *testing.T, m *Model) func() {
		m.screen = screenNav
		cmd := m.storeSecret(managetest.Proof(t), "reader", "token", "synthetic-value")
		return func() { deliver(m, cmd) }
	},
	"payload save": func(t *testing.T, m *Model) func() {
		openSectionByName(t, m, sectionServices)
		m.payloadSaving, m.writes = true, 1
		return func() { m.Update(payloadSavedMsg{err: errors.New("no store")}) }
	},
	"guided setup save": func(t *testing.T, m *Model) func() {
		walkSetup(t, m, 5)
		_, cmd := m.Update(keyMsg("ctrl+s"))
		if !m.wizard.saving {
			t.Fatalf("ctrl+s did not start the save: screen %v", m.screen)
		}
		return func() { deliver(m, cmd) }
	},
	"rename": func(t *testing.T, m *Model) func() {
		seedConnections(t, m, "docs")
		startRename(t, m, sectionServices, "wiki", "handbook")
		pump(t, m, "ctrl+s")
		cmd := sendKey(m, "y")
		return func() { deliver(m, cmd) }
	},
	"update": func(_ *testing.T, m *Model) func() {
		m.screen = screenNav
		cmd := m.runInstall("v1.2.3", func(func(done, total int64)) tea.Msg {
			return updateDoneMsg{err: errors.New("no network")}
		})
		return func() { deliver(m, cmd) }
	},
}

func TestQuittingWaitsForAWriteInFlight(t *testing.T) {
	for name, start := range writeStates {
		t.Run(name, func(t *testing.T) {
			m, _, _ := newModel(t)
			finish := start(t, m)
			press(t, m, "ctrl+c")
			if m.quitting || !strings.Contains(flatText(screenOf(m)), "ctrl+c again quits anyway") {
				t.Fatalf("ctrl+c during the write: quitting %v\n%s", m.quitting, screenOf(m))
			}
			if m.quit(); m.quitting {
				t.Fatal("quit did not wait")
			}
			finish()
			if strings.Contains(m.said(), "Wait until") || m.quitArmed {
				t.Fatalf("the warning stayed: armed %v, status %q", m.quitArmed, m.said())
			}
			press(t, m, "ctrl+c")
			if !m.quitting && m.screen != screenLeave {
				t.Fatalf("ctrl+c after the write did nothing: screen %v", m.screen)
			}
		})
		t.Run(name+" forced", func(t *testing.T) {
			m, _, _ := newModel(t)
			start(t, m)
			press(t, m, "ctrl+c", "ctrl+c")
			if !m.quitting {
				t.Fatal("the second ctrl+c did not quit")
			}
		})
	}
}

func TestQOnTheTabLineWaitsForAWriteInFlight(t *testing.T) {
	for _, name := range []string{"secret write", "update"} {
		t.Run(name, func(t *testing.T) {
			m, _, _ := newModel(t)
			finish := writeStates[name](t, m)
			press(t, m, "q", "q")
			if m.quitting || !strings.Contains(flatText(screenOf(m)), "Wait until") {
				t.Fatalf("q during the write: quitting %v\n%s", m.quitting, screenOf(m))
			}
			finish()
			m.screen = screenNav
			press(t, m, "q")
			if !m.quitting {
				t.Fatal("q after the write did not quit")
			}
		})
	}
}

// ctrl+c that cancelled a selftest still waits for a write once the run has returned.
func TestCtrlCAfterASelftestWaitsForAWrite(t *testing.T) {
	m, _, _ := newModel(t)
	finish := writeStates["secret write"](t, m)
	m.st, m.screen = &selftestState{cancel: func() {}}, screenSelftest
	press(t, m, "ctrl+c")
	m.Update(selftestMsg{done: true, err: errors.New("cancelled")})
	if m.quitting || !m.quitArmed {
		t.Fatalf("after the selftest: quitting %v, armed %v", m.quitting, m.quitArmed)
	}
	finish()
	if m.quitting || m.quitArmed {
		t.Fatalf("after the write: quitting %v, armed %v", m.quitting, m.quitArmed)
	}
}
