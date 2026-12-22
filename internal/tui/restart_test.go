package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestAnInvalidHandoffIsIgnored(t *testing.T) {
	valid := `{"v":1,"from":"v0.4.0","to":"v0.5.0","unlocked":true}`
	if decodeHandoff(valid) == nil {
		t.Fatal("the valid handoff was refused")
	}
	for name, value := range map[string]string{
		"not json":       "v0.4.0",
		"unknown":        `{"v":2,"from":"a","to":"b"}`,
		"no version":     `{"from":"a","to":"b"}`,
		"no from":        `{"v":1,"to":"b"}`,
		"no to":          `{"v":1,"from":"a"}`,
		"control":        `{"v":1,"from":"a\u001b[2J","to":"b"}`,
		"long field":     `{"v":1,"from":"` + strings.Repeat("a", maxHandoffField+1) + `","to":"b"}`,
		"long handoff":   `{"v":1,"from":"a","to":"b","x":"` + strings.Repeat("a", maxHandoffBytes) + `"}`,
		"wrong type":     `{"v":1,"from":1,"to":"b"}`,
		"unlocked as no": `{"v":1,"from":"a","to":"b","unlocked":"yes"}`,
	} {
		if h := decodeHandoff(value); h != nil {
			t.Errorf("%s: %+v was accepted", name, h)
		}
	}

	t.Setenv(handoffEnv, `{"v":1,"from":"a","to":"b"}`)
	if takeHandoff() == nil {
		t.Error("the handoff in the environment was not read")
	}
	if _, ok := os.LookupEnv(handoffEnv); ok {
		t.Error("the handoff stayed in the environment")
	}
	t.Setenv(handoffEnv, "garbage")
	if takeHandoff() != nil {
		t.Error("garbage was accepted")
	}
	if _, ok := os.LookupEnv(handoffEnv); ok {
		t.Error("garbage stayed in the environment")
	}
}

func TestTheNewEditorOpensTheUnlockDialogOnlyForAVaultLockedByTheUpdate(t *testing.T) {
	h := &handoff{Version: 1, From: "v0.4.0", To: "v0.5.0", Unlocked: true}

	locked, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", false)
	locked.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	locked.adopt(h)
	if locked.screen != screenVaultUnlock {
		t.Fatalf("screen = %v, want the unlock dialog", locked.screen)
	}
	if view := askedText(locked); !strings.Contains(locked.render(), "Unlock vault") ||
		!strings.Contains(view, "updated from v0.4.0 to v0.5.0") {
		t.Errorf("the dialog does not name the update:\n%s", view)
	}
	press(t, locked, "esc")
	if locked.screen != screenNav {
		t.Errorf("esc left screen %v", locked.screen)
	}
	if state, _ := locked.secrets.Vault().State(); state != "locked" {
		t.Errorf("esc left the vault %v, want locked", state)
	}

	for name, build := range map[string]func() (*Model, *handoff){
		"unlocked before, still unlocked": func() (*Model, *handoff) {
			m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", true)
			return m, h
		},
		"locked before": func() (*Model, *handoff) {
			m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", false)
			return m, &handoff{Version: 1, From: "v0.4.0", To: "v0.5.0"}
		},
		"unencrypted": func() (*Model, *handoff) { return unencryptedVaultModel(t), h },
		"no vault": func() (*Model, *handoff) {
			m, _, _ := newModel(t)
			return m, h
		},
	} {
		m, handoff := build()
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
		m.adopt(handoff)
		if m.screen != screenNav {
			t.Errorf("%s: screen %v, want no dialog", name, m.screen)
		}
		if !strings.Contains(m.render(), "qconnect updated from v0.4.0 to v0.5.0") {
			t.Errorf("%s: the update is not reported:\n%s", name, m.render())
		}
	}
}

func TestTheUnlockDialogAfterAnUpdateComesBeforeTheChosenStartArea(t *testing.T) {
	for name, answer := range map[string]func(*Model){
		"esc":        func(m *Model) { press(t, m, "esc") },
		"passphrase": func(m *Model) { typeText(t, m, "hunter2"); pump(t, m, "enter") },
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", false)
			m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
			m.start = areaConnections
			m.adopt(&handoff{Version: 1, From: "v0.4.0", To: "v0.5.0", Unlocked: true})
			m.Init()
			if m.screen != screenVaultUnlock {
				t.Fatalf("screen = %v, want the unlock dialog", m.screen)
			}
			if view := askedText(m); !strings.Contains(view, "updated from v0.4.0 to v0.5.0") {
				t.Errorf("the dialog does not name the update:\n%s", view)
			}
			answer(m)
			if m.screen != screenNav || m.section != sectionConnections {
				t.Errorf("screen %v, section %v; want the tab line on Connections", m.screen, m.section)
			}
			wantState := name == "passphrase"
			if got := m.vaultPlace().Unlocked(); got != wantState {
				t.Errorf("vault unlocked = %v, want %v", got, wantState)
			}
		})
	}
}

func TestTheUnlockDialogNamesTheUpdateOnlyUntilItIsAnswered(t *testing.T) {
	const note = "updated from v0.4.0 to v0.5.0"
	for name, answer := range map[string]func(*Model){
		"esc": func(m *Model) { press(t, m, "esc") },
		"passphrase": func(m *Model) {
			typeText(t, m, "hunter2")
			pump(t, m, "enter", "ctrl+l", "y")
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newEncryptedVaultModel(t, filepath.Join(t.TempDir(), "qconnect"), "hunter2", false)
			m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
			m.adopt(&handoff{Version: 1, From: "v0.4.0", To: "v0.5.0", Unlocked: true})
			typeText(t, m, "wrong")
			pump(t, m, "enter")
			if view := askedText(m); m.screen != screenVaultUnlock || m.fail == "" || !strings.Contains(view, note) {
				t.Fatalf("screen %v, failure %q after a wrong passphrase, want the dialog naming the update:\n%s",
					m.screen, m.fail, view)
			}
			answer(m)
			if m.vaultPlace().Unlocked() || m.screen == screenVaultUnlock {
				t.Fatalf("screen %v, vault unlocked %v; want a locked vault and no dialog", m.screen, m.vaultPlace().Unlocked())
			}
			pump(t, m, "ctrl+l")
			if view := askedText(m); m.screen != screenVaultUnlock || strings.Contains(view, note) {
				t.Errorf("screen %v, want the unlock dialog without the update:\n%s", m.screen, view)
			}
		})
	}
}
