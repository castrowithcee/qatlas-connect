package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// sendKey sends one key and returns its command without running it: the store that has not answered yet.
func sendKey(m *Model, key string) tea.Cmd {
	_, cmd := m.Update(keyMsg(key))
	return cmd
}

func renamingService(t *testing.T) (*Model, string) {
	t.Helper()
	m, _, path := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	seedConnections(t, m, "docs")
	startRename(t, m, sectionServices, "wiki", "handbook")
	return m, path
}

// planInBackground presses f2 and checks that the editor stays usable while the dry run is worked out.
func planInBackground(t *testing.T, m *Model) {
	t.Helper()
	plan := sendKey(m, "ctrl+s")
	if plan == nil || m.screen != screenForm || m.rename != nil || m.busy == "" {
		t.Fatalf("f2 = screen %v busy %q, want the form and a plan still running", m.screen, m.busy)
	}
	if view := screenOf(m); !strings.Contains(view, m.busy) {
		t.Errorf("the screen does not say what runs:\n%s", view)
	}
	if again := sendKey(m, "ctrl+s"); again != nil || m.said() == "" {
		t.Fatalf("a second rename started while planning: status %q", m.said())
	}
	deliver(m, plan)
	if m.screen != screenRename || m.busy != "" || m.vaultBusy {
		t.Fatalf("answer = screen %v busy %q fail %q", m.screen, m.busy, m.fail)
	}
}

func TestRenamePlansAndWritesInTheBackground(t *testing.T) {
	m, path := renamingService(t)
	planInBackground(t, m)

	write := sendKey(m, "y")
	if write == nil || m.writes != 1 || m.busy == "" {
		t.Fatalf("y = writes %d busy %q, want a write still running", m.writes, m.busy)
	}
	if _, ok := storedConfig(t, path).Services["wiki"]; !ok {
		t.Fatal("y wrote on the event loop")
	}
	if view := screenOf(m); !strings.Contains(view, "renaming") {
		t.Errorf("the dry run does not say that it is being carried out:\n%s", view)
	}
	if again := sendKey(m, "y"); again != nil {
		t.Fatal("a second y started a second write")
	}
	deliver(m, write)
	if m.fail != "" || m.screen != screenList || m.writes != 0 || m.busy != "" || m.vaultBusy {
		t.Fatalf("done = screen %v fail %q writes %d busy %q", m.screen, m.fail, m.writes, m.busy)
	}
}

func TestALateRenamePlanIsDropped(t *testing.T) {
	m, _ := renamingService(t)

	plan := sendKey(m, "ctrl+s")
	pump(t, m, "esc", "d")
	if m.screen != screenList {
		t.Fatalf("leaving = screen %v", m.screen)
	}
	m.say("kept")
	deliver(m, plan)
	if m.screen != screenList || m.rename != nil || m.said() != "kept" || m.fail != "" || m.busy != "" || m.vaultBusy {
		t.Fatalf("late plan = screen %v status %q fail %q busy %q", m.screen, m.said(), m.fail, m.busy)
	}
}

func TestARenameAnsweredAfterLeavingKeepsTheScreen(t *testing.T) {
	m, path := renamingService(t)

	deliver(m, sendKey(m, "ctrl+s"))
	write := sendKey(m, "y")
	pump(t, m, "esc")
	if m.screen != screenForm || m.said() != "" {
		t.Fatalf("leaving the write = screen %v status %q, want the form and no word of a cancel", m.screen, m.said())
	}
	if sendKey(m, "ctrl+s"); m.busy == "" || m.writes != 1 {
		t.Fatalf("saving while the rename is written: busy %q writes %d", m.busy, m.writes)
	}
	deliver(m, write)
	if m.screen != screenForm || m.editing != "handbook" || m.fail != "" || m.writes != 0 || m.busy != "" {
		t.Fatalf("done = screen %v editing %q fail %q writes %d", m.screen, m.editing, m.fail, m.writes)
	}
	if _, ok := m.cfg.Services["handbook"]; !ok || !strings.Contains(m.said(), "Renamed service wiki to handbook") {
		t.Errorf("services %v status %q, want the loaded state renamed", m.cfg.Services, m.said())
	}
	pump(t, m, "ctrl+s")
	if m.fail != "" || storedConfig(t, path).Services["handbook"].Provider == "" {
		t.Errorf("saving the form afterwards = %q", m.fail)
	}
}

func TestAFailedRenameGivesBackTheWrite(t *testing.T) {
	m, path := renamingService(t)

	deliver(m, sendKey(m, "ctrl+s"))
	foreignWriters[0].write(t, newTestStore(t, path), "theirs")
	pump(t, m, "y")
	if m.fail == "" || m.screen != screenForm || m.writes != 0 || m.busy != "" || m.vaultBusy {
		t.Fatalf("refused rename = screen %v fail %q writes %d busy %q", m.screen, m.fail, m.writes, m.busy)
	}
}
