package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpKnown is the list of all screen IDs, built once for the tests that walk many screens.
var helpKnown = allHelpScreens()

// maskedProbe is typed into masked dialogs; it must never reach the help or a message.
const maskedProbe = "probe-entry-no-real-value"

// f9RoundTrip opens the help with F9 over what stands on the screen and closes it with F9 again. It requires the
// same modal, the same screen, the same picture and the same state of the work in the background as before, and
// returns the page the help opened on.
func f9RoundTrip(t *testing.T, m *Model) (topic, page string) {
	t.Helper()
	m.render()
	modal, screenBefore, under := m.modal, m.screen, len(m.modalsUnder)
	before, busy, testing := ansi.Strip(m.render()), m.busy, m.testing
	press(t, m, "f9")
	if !helpOpen(m) || len(m.modalsUnder) != under+boolInt(modal != nil) {
		t.Fatalf("f9 did not open the help over the screen %v: help %v, modals under %d", screenBefore, helpOpen(m), len(m.modalsUnder))
	}
	if m.fail != "" {
		t.Fatalf("the help reported %q", m.fail)
	}
	topic, page = helpOf(m).Page()
	help := ansi.Strip(m.render())
	press(t, m, "f9")
	if helpOpen(m) || m.modal != modal || m.screen != screenBefore || len(m.modalsUnder) != under {
		t.Fatalf("f9 did not close the help: help %v, modal kept %v, screen %v", helpOpen(m), m.modal == modal, m.screen)
	}
	if after := ansi.Strip(m.render()); after != before {
		t.Errorf("the screen differs after the help:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if m.busy != busy || m.testing != testing {
		t.Errorf("the help changed the work in the background: busy %q -> %q, testing %v -> %v", busy, m.busy, testing, m.testing)
	}
	if strings.Contains(help, maskedProbe) {
		t.Errorf("the help shows a masked entry:\n%s", help)
	}
	return topic, page
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// F9 opens the help over a dialog with a masked input; what was typed stays in the dialog and shows nowhere else.
func TestF9OpensTheHelpOverAMaskedDialogAndKeepsItsInput(t *testing.T) {
	m := cmdModel(t)
	m.openVaultUnlockPrompt(m.screen)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	typeText(t, m, maskedProbe)
	m.render()
	if m.question == nil || m.question.Value() != maskedProbe {
		t.Fatalf("the dialog holds %v, want the typed entry", m.question)
	}
	f9RoundTrip(t, m)
	if m.question == nil || m.question.Value() != maskedProbe || m.modal != m.question {
		t.Fatalf("the entry is gone after the help: question %v", m.question)
	}
	if dump := fmt.Sprintf("%v %v %v %v", m.fail, m.said(), m.busy, m.pathValue); strings.Contains(dump, maskedProbe) {
		t.Errorf("a message holds the masked entry: %s", dump)
	}
	press(t, m, "?")
	if helpOpen(m) {
		t.Error("? opened the help in a dialog that takes text")
	}
}

// F9 opens the page of what stands on the screen: a question, a list of values, the template choice.
func TestF9OpensThePageOfWhatStandsOnTheScreen(t *testing.T) {
	t.Run("delete question", func(t *testing.T) {
		m := sizedModel(groupModel(t), 140, 40)
		openSectionByName(t, m, sectionCredentials)
		press(t, m, firstKey(t, actDelete))
		m.render()
		if topic, page := f9RoundTrip(t, m); topic != "common" || page != "delete" {
			t.Errorf("page %s/%s, want common/delete", topic, page)
		}
	})
	t.Run("list of values", func(t *testing.T) {
		m := tickForm(t, 100)
		press(t, m, "enter")
		if !valuePickerOpen(m) {
			t.Fatal("the picker is not open")
		}
		typeText(t, m, "cre")
		query := m.valuePick.list.Query()
		if topic, page := f9RoundTrip(t, m); topic != "common" || page != "choose" {
			t.Errorf("page %s/%s, want common/choose", topic, page)
		}
		if m.valuePick.list.Query() != query || query != "cre" {
			t.Errorf("the search of the picker is %q after the help, want %q", m.valuePick.list.Query(), "cre")
		}
	})
	t.Run("template choice", func(t *testing.T) {
		m := sizedModel(groupModel(t), 120, 40)
		openSectionByName(t, m, sectionServices)
		press(t, m, "n")
		if !choiceOpen(m, screenTemplate) {
			t.Fatalf("the template choice is not open on screen %v", m.screen)
		}
		press(t, m, "down")
		before := m.template.list
		if topic, page := f9RoundTrip(t, m); topic != "common" || page != "template" {
			t.Errorf("page %s/%s, want common/template", topic, page)
		}
		if m.template.list != before {
			t.Error("the choice was built anew")
		}
	})
	t.Run("overview", func(t *testing.T) {
		m := cmdModel(t)
		m.section, m.screen = sectionOverview, screenNav
		if topic, page := f9RoundTrip(t, m); topic != "start" || page != "index" {
			t.Errorf("page %s/%s, want start/index", topic, page)
		}
	})
}

// F9 opens the help from the other parts over the screen too, and from the text of a form and a list.
func TestF9OpensTheHelpOverEveryPartOfTheKit(t *testing.T) {
	cases := map[string]func(t *testing.T) *Model{
		"command line": func(t *testing.T) *Model {
			m := cmdModel(t)
			press(t, m, ":")
			typeText(t, m, "log")
			return m
		},
		"explanation": func(t *testing.T) *Model {
			m := cmdModel(t)
			m.openExplanation(infoSubject{title: "word", long: "what it means"})
			return m
		},
		"provider table": func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 120, 40)
			openSectionByName(t, m, sectionConnections)
			m.openForm("")
			focusField(t, m, providerLabel)
			press(t, m, "enter")
			if !choiceOpen(m, screenProviders) {
				t.Fatalf("the provider table is not open on screen %v", m.screen)
			}
			typeText(t, m, "a")
			return m
		},
		"search line of a list": func(t *testing.T) *Model {
			m := cmdModel(t)
			seedServices(t, m, "a-one")
			m.screen = screenList
			press(t, m, "/")
			typeText(t, m, "on")
			return m
		},
		"text row of a form": func(t *testing.T) *Model {
			m := cmdModel(t)
			addService(t, m, "wiki", "https://wiki.example.invalid")
			openSectionByName(t, m, sectionServices)
			pressNew(t, m)
			typeText(t, m, "ab")
			return m
		},
		"date form": func(t *testing.T) *Model {
			m := activityLog(t).wideModel(false, "")
			openLogDates(t, m)
			return m
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) { f9RoundTrip(t, build(t)) })
	}
}

// F9 gives way to the recording of a key, where the key itself is the answer.
func TestF9IsTheKeyBoundWhileAKeyIsRecorded(t *testing.T) {
	keepKeys(t)
	m, _ := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	focusKeyRow(t, m, "info key")
	press(t, m, "enter", "f9")
	if helpOpen(m) {
		t.Fatal("f9 opened the help while a key was recorded")
	}
}

// The help stays over a running test of a connection and neither stops nor starts it again.
func TestTheHelpLeavesWorkInTheBackgroundAlone(t *testing.T) {
	m := cmdModel(t)
	m.openVaultUnlockPrompt(m.screen)
	m.busy = "checking something"
	m.vaultBusy = true
	f9RoundTrip(t, m)
	if !m.vaultBusy || m.busy == "" {
		t.Errorf("the help ended the work: busy %q vaultBusy %v", m.busy, m.vaultBusy)
	}
}

// A click and a paste work in the help over a screen: the search takes what is pasted.
func TestTheHelpTakesPasteAndClicks(t *testing.T) {
	m := cmdModel(t)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 110})
	press(t, m, "f9", "/")
	m.Update(tea.PasteMsg{Content: "Welcome"})
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Welcome › Welcome") {
		t.Errorf("the search holds no pasted text:\n%s", view)
	}
	press(t, m, "esc")
	press(t, m, "o")
	if view := ansi.Strip(m.render()); !strings.Contains(view, "Dialogs and lists") {
		t.Errorf("the table of contents does not list the topics:\n%s", view)
	}
	clickOn(t, m, "Delete")
	if topic, page := helpOf(m).Page(); topic != "common" || page != "delete" {
		t.Errorf("a click on an entry opened %s/%s, want common/delete", topic, page)
	}
}

// Every screen of the visual snapshots names only IDs that exist, and the help opens and closes over it with
// the same picture.
func TestTheScreensOfTheSnapshotsNameKnownIDs(t *testing.T) {
	fixtures, err := filepath.Abs(visualDir)
	mustNoError(t, err)
	known := helpKnown
	for _, shot := range visualShots() {
		t.Run(shot.name, func(t *testing.T) {
			visualSetup(t, shot.noColor)
			m := visualModel(t, fixtures, shot.width, shot.height, shot.theme)
			shot.show(t, m)
			assertKnownScreens(t, m, known)
			// The overview of the areas and the notice of a terminal too small take no help key, and an open help
			// closes on it.
			if m.menu == nil && !m.helpShown() && !m.activeScreenTooSmall() {
				f9RoundTrip(t, m)
			}
		})
	}
}

// assertKnownScreens requires every ID the help is opened with to be in known, the last one an area.
func assertKnownScreens(t *testing.T, m *Model, known []string) {
	t.Helper()
	ids := m.helpScreens()
	for _, id := range ids {
		if !containsString(known, id) {
			t.Errorf("screen %v shows the ID %q, which is not in the list of all IDs", m.screen, id)
		}
	}
	if last := ids[len(ids)-1]; !containsString(areaHelps(), last) {
		t.Errorf("the IDs %q end in no area", ids)
	}
}

// areaHelps are the IDs of the areas.
func areaHelps() []string {
	var ids []string
	for a := area(0); a < areaCount; a++ {
		ids = append(ids, areaHelp(a))
	}
	return ids
}

func containsString(list []string, s string) bool { return slices.Contains(list, s) }

// The line of the help that points to the action overview opens it over a question too, and the question is back
// once both are closed.
func TestTheHelpLeadsToTheActionOverviewOverAQuestion(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionCredentials)
	press(t, m, firstKey(t, actDelete))
	m.render()
	question := m.modal
	press(t, m, "f9")
	m.modalDone(actActions)
	if !overviewOpen(m) {
		t.Fatal("the line of the help did not open the action overview")
	}
	press(t, m, "esc")
	if m.modal != question || question == nil {
		t.Errorf("the question is not back: %T", m.modal)
	}
}

// The detail pane beside a list is a state of its own while it has the focus.
func TestTheFocusedDetailPaneNamesItsOwnScreen(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionConnections)
	m.render()
	if ids := m.helpScreens(); ids[0] != "connections/list" {
		t.Fatalf("the list names %q", ids)
	}
	m.detailFocus = true
	if !m.detailFocused() {
		t.Fatal("the pane took no focus")
	}
	if ids := m.helpScreens(); ids[0] != "connections/detail" {
		t.Errorf("the focused pane names %q, want connections/detail first", ids)
	}
}
