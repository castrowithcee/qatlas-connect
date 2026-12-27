package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// The kit owns the keys of its standard actions and those that edit text: no key of Connect is one of them. Only
// the answers of a question and the keys of the help stand on a level that never meets the others.
func TestNoOwnKeyCoversAKeyOfTheKit(t *testing.T) {
	owner := map[string]action{}
	for _, k := range []string{"ctrl+a", "ctrl+c", "ctrl+v", "ctrl+x", "ctrl+y", "ctrl+z"} {
		owner[k] = "text editing"
	}
	var standard []action
	for _, a := range kit.StandardActions() {
		standard = append(standard, a.ID)
		for _, k := range a.DefaultKeys {
			owner[k] = a.ID
		}
	}
	for _, a := range keyTable {
		if slices.Contains(standard, a.ID) || a.Level == kit.LevelConfirm || a.Level == kit.LevelHelp {
			continue
		}
		for _, k := range a.DefaultKeys {
			if of, taken := owner[k]; taken {
				t.Errorf("%s holds %q, the key of %s", a.ID, k, of)
			}
		}
	}
}

// The keys of desktop applications act on every list with entries, each beside its letter.
func TestDeleteAndF2ActOnTheListsAsTheirLetters(t *testing.T) {
	for _, s := range []section{sectionServices, sectionCredentials, sectionConnections} {
		for _, key := range []string{"delete", "d"} {
			m := groupModel(t)
			openSectionByName(t, m, s)
			press(t, m, key)
			if m.screen != screenConfirm || m.question == nil {
				t.Errorf("%s: %s = screen %v, want the question before deleting", s.key(), key, m.screen)
			}
		}
		for _, key := range []string{"f2", "r"} {
			m := groupModel(t)
			openSectionByName(t, m, s)
			pump(t, m, key)
			if m.screen != screenForm || m.fields[m.focus].label != "name" {
				t.Errorf("%s: %s = screen %v, want the form on the name", s.key(), key, m.screen)
			}
		}
	}
	targets := func() *Model {
		m, _, _ := plainTargetsModel(t)
		openConnection(t, m, "gh")
		openTargetList(t, m)
		return m
	}
	if m := targets(); true {
		if press(t, m, "f2"); !m.labelEdit {
			t.Error("F2 on a target does not open its label")
		}
	}
	if m := targets(); true {
		if press(t, m, "delete"); !m.targetRemove {
			t.Error("delete on a target does not ask")
		}
	}
	m := targets()
	press(t, m, "esc")
	focusField(t, m, pathsLabel)
	press(t, m, "enter")
	addPath(t, m, filepath.Join(t.TempDir(), "place"))
	if press(t, m, "delete"); !m.pathRemove {
		t.Error("delete on a path does not ask")
	}
}

// F2 saves nothing: neither a form nor a step of the guided setup takes it, where ctrl+s and the button act.
func TestF2NeitherSavesNorGoesOn(t *testing.T) {
	m, _ := startServiceForm(t)
	pump(t, m, "f2")
	if _, saved := m.cfg.Services["wiki"]; saved || m.screen != screenForm || m.fail != "" {
		t.Errorf("F2 on a form: saved %v, screen %v, fail %q", saved, m.screen, m.fail)
	}
	if pump(t, m, "ctrl+s"); m.cfg.Services["wiki"].BaseURL == "" {
		t.Errorf("ctrl+s did not save the form: %q", m.fail)
	}

	setup := setupAt(t, stepService, 150, 42)
	fillSetupStep(setup)
	if pump(t, setup, "f2"); setup.wizard.step != stepService {
		t.Fatalf("F2 left the step for step %d", setup.wizard.step)
	}
	if pump(t, setup, "ctrl+s"); setup.wizard.step == stepService {
		t.Errorf("ctrl+s stays on the step: %q", setup.fail)
	}
}

// F8 removes a field of a payload secret, and so does its button.
func TestThePayloadFieldHasAButtonThatRemovesIt(t *testing.T) {
	h := newPayloadHarness(t, false)
	sizedModel(h.m, 140, 40)
	h.startPayload(t, "login", storageKeyring, "synthetic")
	h.addField(t, "username", canaryPayload)
	press(t, h.m, "shift+tab")
	clickButton(t, h.m, actRemoveField)
	if !strings.Contains(buttonText(barButtons(h.m)), "y remove  n keep") {
		t.Fatalf("the button does not ask:\n%s", h.m.render())
	}
	press(t, h.m, "y")
	if rows := h.m.payloadRows(); len(rows) != 0 {
		t.Errorf("the field stays: %v", rows)
	}
}

// keyCopy presses ctrl+c and returns what it handed to the terminal.
func keyCopy(m *Model) (string, bool) {
	_, cmd := m.Update(keyMsg("ctrl+c"))
	return clipboardOf(cmd)
}

// ctrl+c copies what is marked in a field and never quits there; without anything marked it does nothing.
func TestCtrlCCopiesWhatIsMarkedInAField(t *testing.T) {
	m, _ := startServiceForm(t)
	if text, ok := keyCopy(m); ok || m.quitting || m.screen != screenForm {
		t.Fatalf("ctrl+c without a selection copied %q (%v), quitting %v screen %v", text, ok, m.quitting, m.screen)
	}
	press(t, m, "ctrl+a")
	for range 2 {
		if text, ok := keyCopy(m); !ok || text != "https://wiki.example.invalid" || m.quitting || m.screen != screenForm {
			t.Fatalf("ctrl+c on a marked field copied %q (%v), quitting %v screen %v", text, ok, m.quitting, m.screen)
		}
	}
}

// ctrl+c copies the text marked with the mouse and quits only once nothing is marked.
func TestCtrlCCopiesTheMarkedTextBeforeItQuits(t *testing.T) {
	m := helpOverConnections(t)
	marked, _ := dragOver(t, m, "This list shows", "the route an agent")
	for range 2 {
		if text, ok := keyCopy(m); !ok || text != marked || m.quitting || !helpOpen(m) {
			t.Fatalf("ctrl+c on marked text copied %q (%v), quitting %v, want %q", text, ok, m.quitting, marked)
		}
	}
	press(t, m, "down")
	if _, ok := keyCopy(m); ok || !m.quitting {
		t.Errorf("ctrl+c after the selection went copied %v, quitting %v", ok, m.quitting)
	}
}

// No key takes a masked value to the clipboard or into another field, and a revealed token value is no text to
// mark, so ctrl+c copies none of it.
func TestKeysNeverCopyAMaskedValue(t *testing.T) {
	const typed = "canary-typed-phrase"
	secretForm := func() *Model {
		h := newPayloadHarness(t, false)
		h.startPayload(t, "login", storageKeyring, "synthetic")
		h.addField(t, "username", typed)
		press(t, h.m, "shift+tab")
		return h.m
	}
	for name, m := range map[string]*Model{"dialog": passphrasePrompt(t), "form": secretForm()} {
		if name == "dialog" {
			typeText(t, m, typed)
		}
		press(t, m, "ctrl+a")
		for _, key := range []string{"ctrl+c", "ctrl+x"} {
			_, cmd := m.Update(keyMsg(key))
			if text, ok := clipboardOf(cmd); ok {
				t.Errorf("%s: %s copied %q from a masked field", name, key, text)
			}
		}
	}
	service, _ := startServiceForm(t)
	press(t, service, "ctrl+v")
	if text := service.fieldValue("base url"); strings.Contains(text, typed) {
		t.Errorf("ctrl+v brought the masked value back: %q", text)
	}

	store, dir, v := newTokenFixture(t)
	token := fixtureToken(t, v, "kunde-a-ci", nil, "personal")
	m := sizedModel(openApprovalModel(t, store, dir), 120, 40)
	openTokensUnlocked(t, m)
	pump(t, m, "enter", "V")
	x, y := cellOf(t, m, token.Value)
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x + ansi.StringWidth(token.Value) - 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x + ansi.StringWidth(token.Value) - 1, Y: y, Button: tea.MouseLeft})
	if text, _ := keyCopy(m); strings.Contains(text, token.Value) {
		t.Errorf("ctrl+c copied the token value: %q", text)
	}
}
