package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"
)

// namesHelp reports whether text names the help by a key that opens it.
func namesHelp(text string) bool {
	return strings.Contains(text, keyLabel(actHelp)+" "+tr(kit.TextKeyHelp)) || strings.Contains(text, keyLabel(actHelpF9)+" "+tr(kit.TextKeyHelp))
}

// Where the footer has to give up groups of keys, the help key stays.
func TestFooterKeepsTheHelpKeyWhereGroupsAreDropped(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 30})
	m.screen = screenNav
	if foot := footerText(m); !namesHelp(ansi.Strip(foot)) {
		t.Errorf("full width footer = %q, want the help group", foot)
	}
	m.Update(tea.WindowSizeMsg{Width: minimumWidth, Height: 30})
	if full := flatText(strings.ReplaceAll(m.screenKeys, " · ", " ")); full == "" {
		t.Fatal("the screen names no keys")
	}
	if foot := ansi.Strip(footerText(m)); !namesHelp(foot) {
		t.Errorf("narrow footer = %q, want the help group", foot)
	}
}

// assertOverviewListsTheKeysOfTheScreen opens the action overview over the current screen of m and checks that
// it lists every key group of the screen.
func assertOverviewListsTheKeysOfTheScreen(t *testing.T, m *Model) {
	t.Helper()
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 80})
	m.render()
	if m.screenKeys == "" {
		t.Fatal("the screen handed no keys to the footer")
	}
	hints := m.keyHints(m.screenKeys)
	if m.modal != nil {
		hints = m.modal.Hints()
	}
	groups := keymap.Hints(hints, m.actionFocus(), translator(false))
	m.openActions()
	if !overviewOpen(m) {
		t.Fatalf("the action overview did not open: %q", m.fail)
	}
	plain := ansi.Strip(m.render())
	if !strings.Contains(plain, "This screen") {
		t.Fatalf("the overview does not list the screen's keys:\n%s", plain)
	}
	if len(groups) == 0 {
		t.Fatal("the screen names no key group")
	}
	for _, g := range groups {
		for _, k := range g.Keys {
			if !strings.Contains(plain, k.Keys) {
				t.Errorf("the keys %q of group %q are not listed:\n%s", k.Keys, g.Text(), plain)
			}
		}
	}
	assertViewFits(t, m.render(), 120, 80)
}

// The action overview lists every key group of the screen it was opened from, also those the footer had to
// drop.
func TestActionOverviewListsEveryKeyGroupOfTheScreen(t *testing.T) {
	t.Run("list", func(t *testing.T) {
		m, _, _ := newModel(t)
		seedConnections(t, m, "a", "b")
		openSectionByName(t, m, sectionConnections)
		m.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
		m.render()
		assertOverviewListsTheKeysOfTheScreen(t, m)
	})
	t.Run("form", func(t *testing.T) {
		m, _, _ := newModel(t)
		seedConnections(t, m, "a")
		openSectionByName(t, m, sectionConnections)
		pressNew(t, m)
		m.screen = screenForm
		assertOverviewListsTheKeysOfTheScreen(t, m)
	})
	t.Run("picker", func(t *testing.T) {
		reg := wikiRegistry(t)
		m, _ := toolsModel(t, reg, nil)
		openSectionByName(t, m, sectionConnections)
		pressNew(t, m)
		typeText(t, m, "fresh")
		focusField(t, m, accessLabel)
		selectChoice(t, m, accessTools)
		focusField(t, m, toolListLabel)
		press(t, m, "enter")
		if !toolPickerOpen(m) {
			t.Fatalf("screen %v, want the picker", m.screen)
		}
		assertOverviewListsTheKeysOfTheScreen(t, m)
	})
}

// The help ends its first topic with the line to the action overview, and a click on it opens the overview.
func TestHelpLeadsToTheActionOverview(t *testing.T) {
	m := sizedModel(groupModel(t), 120, 40)
	openSectionByName(t, m, sectionConnections)
	press(t, m, "?")
	m.render()
	press(t, m, "end")
	if plain := ansi.Strip(m.render()); !strings.Contains(plain, "All keys:") || !strings.Contains(plain, "k/F4") {
		t.Fatalf("the help does not point to the action overview:\n%s", plain)
	}
	clickOn(t, m, "k/F4")
	if helpOpen(m) || !overviewOpen(m) {
		t.Fatalf("a click on the line: help open %v, overview open %v", helpOpen(m), overviewOpen(m))
	}
}

// F9, the second way of the help, opens it wherever ? does and also from a text line, where it types nothing,
// and from an input dialog. The help closes on it as on ?.
func TestF9OpensTheHelpAlsoFromATextLine(t *testing.T) {
	m := cmdModel(t)
	seedServices(t, m, "a-one")
	m.screen = screenList
	press(t, m, "f9")
	if !helpOpen(m) {
		t.Fatal("f9 on a list does not open the help")
	}
	press(t, m, "f9")
	if helpOpen(m) {
		t.Fatal("f9 does not close the help")
	}

	press(t, m, "/")
	typeText(t, m, "on")
	press(t, m, "f9")
	if !helpOpen(m) {
		t.Fatal("f9 on the search line does not open the help")
	}
	press(t, m, "esc")
	if m.list.Query() != "on" {
		t.Errorf("the search line holds %q after the help, want %q", m.list.Query(), "on")
	}
	press(t, m, "esc", "esc")

	addService(t, m, "wiki", "https://wiki.example.invalid")
	openSectionByName(t, m, sectionServices)
	pressNew(t, m)
	typeText(t, m, "ab")
	press(t, m, "f9")
	if !helpOpen(m) {
		t.Fatal("f9 in a text row of a form does not open the help")
	}
	press(t, m, "esc")
	if m.screen != screenForm || m.fieldValue("name") != "ab" {
		t.Errorf("f9 in a text row: screen %v name %q, want the form with %q", m.screen, m.fieldValue("name"), "ab")
	}

	m = cmdModel(t)
	m.openVaultUnlockPrompt(m.screen)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(t, m, "f9")
	if !helpOpen(m) || m.screen != screenVaultUnlock {
		t.Errorf("f9 in the passphrase prompt: help %v screen %v, want the help over the prompt", helpOpen(m), m.screen)
	}
}

// Over a question F9 opens the help as ? does, and the question stays.
func TestF9OpensTheHelpOverAQuestion(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionCredentials)
	press(t, m, firstKey(t, actDelete))
	m.render()
	press(t, m, "f9")
	if !helpOpen(m) {
		t.Fatal("f9 does not open the help over the question")
	}
	press(t, m, "esc")
	m.render()
	if m.screen != screenConfirm || m.question == nil || m.modal != m.question {
		t.Fatalf("closing the help left screen %v without the question", m.screen)
	}
}
