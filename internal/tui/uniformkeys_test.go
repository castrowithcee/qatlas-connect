package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// helpRoundTrip presses ? on the current screen, expects the help, and expects esc to return to the same
// screen.
func helpRoundTrip(t *testing.T, m *Model, what string) {
	t.Helper()
	from := m.screen
	press(t, m, "?")
	if !helpOpen(m) {
		t.Fatalf("? on %s opened screen %v, want the help:\n%s", what, m.screen, screenOf(m))
	}
	press(t, m, "esc")
	if m.screen != from {
		t.Fatalf("esc in the help from %s returned to screen %v, want %v", what, m.screen, from)
	}
}

// freedLetters are letters that do nothing on a screen, such as move: the arrow keys do. Only the help reads o.
var freedLetters = []string{"h", "j", "K", "o", "A"}

func TestFreedLettersDoNothingOnAnyKindOfScreen(t *testing.T) {
	unmoved := func(t *testing.T, m *Model, what string) {
		t.Helper()
		before := m.render()
		for _, k := range freedLetters {
			press(t, m, k)
			if after := m.render(); after != before {
				t.Errorf("%s: %q changed the screen:\n%s", what, k, after)
				return
			}
		}
	}
	lists, _, _ := newModel(t)
	lists.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	seedServices(t, lists, "a-one", "b-two", "c-three")
	for s := section(0); s < sectionCount; s++ {
		lists.section = s
		for _, bar := range []bool{false, true} {
			lists.screen, lists.navZone = screenNav, optionBar(bar)
			unmoved(t, lists, "tab line of "+s.title())
		}
	}
	lists.screen, lists.section = screenNav, sectionServices
	lists.resetList(lists.section)
	press(t, lists, "down", "down")
	if name := selectedName(t, lists); name != "b-two" {
		t.Fatalf("down selected %q, want b-two", name)
	}
	unmoved(t, lists, "list")
	press(t, lists, "d")
	unmoved(t, lists, "question")
	press(t, lists, "esc", "k")
	unmoved(t, lists, "action overview")

	targets, _, _ := knownTargetsModel(t)
	openEntryForm(t, targets, sectionConnections, "gh-a")
	openTargetList(t, targets)
	press(t, targets, "down")
	unmoved(t, targets, "target list")

	summary, _, _, _, _ := newStoreModel(t)
	walkSetup(t, summary, stepSummary)
	unmoved(t, summary, "setup summary")
	helpRoundTrip(t, summary, "the setup summary")
}

func TestLettersAreTextWhereTextIsTyped(t *testing.T) {
	t.Run("list filter", func(t *testing.T) {
		m, _, _ := newModel(t)
		seedServices(t, m, "a-one", "b-two")
		m.screen = screenList
		press(t, m, "/", "l", "Y")
		if got := m.list.Query(); got != "lY" {
			t.Fatalf("filter = %q, want the typed letters", got)
		}
	})
	t.Run("form row", func(t *testing.T) {
		m, _, _ := newModel(t)
		openSectionByName(t, m, sectionServices)
		pressNew(t, m)
		focusField(t, m, "name")
		clearField(t, m)
		typeText(t, m, "hjklY")
		if got := m.fieldValue("name"); got != "hjklY" {
			t.Fatalf("name = %q, want the letters typed as text", got)
		}
	})
	t.Run("typed target line", func(t *testing.T) {
		m, _, _ := knownTargetsModel(t)
		openEntryForm(t, m, sectionConnections, "gh-a")
		openTargetList(t, m)
		press(t, m, "n")
		typeText(t, m, "lY")
		if got := m.targetAdd.query(); got != "lY" {
			t.Fatalf("the add menu line = %q, want the letters as text", got)
		}
	})
	t.Run("target picker search", func(t *testing.T) {
		m := pickerModel(t, &listSource{list: pickPage(group("a"), group("b"))})
		openPicker(t, m)
		press(t, m, "/", "l", "Y")
		if got := m.targetPick.top().query(); got != "lY" {
			t.Fatalf("picker search = %q, want the letters as text", got)
		}
	})
	t.Run("template choice", func(t *testing.T) {
		m, _ := templateModel(t)
		openSectionByName(t, m, sectionConnections)
		press(t, m, "enter")
		m.screen = screenList
		press(t, m, "n", "down", "enter", "l", "Y")
		if !m.template.picking || m.template.list.Query() != "lY" {
			t.Fatalf("picking = %v search = %q, want the letters as search text", m.template.picking,
				m.template.list.Query())
		}
	})
}

func TestQuestionMarkOpensTheHelpWhereNothingIsTyped(t *testing.T) {
	t.Run("provider table", func(t *testing.T) {
		m, _, _ := newModel(t)
		openSectionByName(t, m, sectionServices)
		pressNew(t, m)
		focusField(t, m, providerLabel)
		press(t, m, "enter")
		if !choiceOpen(m, screenProviders) {
			t.Fatalf("screen = %v, want the provider table", m.screen)
		}
		// The table filters as typed, so ? is search text from the first character on.
		press(t, m, "?", "b")
		if !choiceOpen(m, screenProviders) || m.providers.list.Query() != "?b" {
			t.Fatalf("? in the table: screen %v search %q, want it as search text", m.screen,
				m.providers.list.Query())
		}
	})

	t.Run("target list, builder and path list", func(t *testing.T) {
		m, _, _ := knownTargetsModel(t)
		openEntryForm(t, m, sectionConnections, "gh-a")
		openTargetList(t, m)
		helpRoundTrip(t, m, "the target list")
		press(t, m, "d")
		if !m.targetRemove {
			t.Fatal("d did not ask to remove")
		}
		helpRoundTrip(t, m, "the remove question")
		press(t, m, "n", "n")
		if m.targetAdd == nil {
			t.Fatal("n did not open the add menu")
		}
		helpRoundTrip(t, m, "the add menu")
		press(t, m, "x", "?")
		if m.screen != screenTargets || m.targetAdd.query() != "x?" {
			t.Fatalf("? with a line typed: screen %v line %q, want it as text", m.screen, m.targetAdd.query())
		}
		press(t, m, "esc", "esc") // the leave question
		m.screen = screenTargets
		m.targetAdd = nil

		dir := t.TempDir()
		p, _ := toolsModel(t, wikiRegistry(t), map[string]config.Connection{
			"wiki": {Service: "wiki", Credential: "reader", Paths: []string{dir}},
		})
		openEntryForm(t, p, sectionConnections, "wiki")
		openPathList(t, p)
		helpRoundTrip(t, p, "the path list")
		press(t, p, "n", "?")
		if p.screen != screenPaths || !strings.Contains(typedInput(p), "?") {
			t.Fatalf("? in the typed path: screen %v value %q, want it as text", p.screen, typedInput(p))
		}
	})

	t.Run("target picker", func(t *testing.T) {
		m := pickerModel(t, &listSource{list: pickPage(group("a"))})
		openPicker(t, m)
		helpRoundTrip(t, m, "the target picker")
		press(t, m, "/", "x", "?")
		if m.screen != screenTargets || m.targetPick.top().query() != "x?" {
			t.Fatalf("? with a search typed: screen %v search %q, want it as text", m.screen,
				m.targetPick.top().query())
		}
	})

	t.Run("template question and search", func(t *testing.T) {
		m, _ := templateModel(t)
		openSectionByName(t, m, sectionConnections)
		m.screen = screenList
		press(t, m, "n")
		// The question is the kit's list, whose keys are its own: ? opens nothing over it.
		press(t, m, "?")
		if helpOpen(m) || !choiceOpen(m, screenTemplate) {
			t.Fatalf("? on the template question: help %v screen %v, want the question unchanged", helpOpen(m), m.screen)
		}
		press(t, m, "down", "enter")
		if !m.template.picking {
			t.Fatal("enter on the second row did not open the search")
		}
		press(t, m, "?", "g")
		if m.template.list.Query() != "?g" {
			t.Fatalf("search = %q, want ? as search text", m.template.list.Query())
		}
	})

	t.Run("confirmations and the leave question", func(t *testing.T) {
		m, _, _ := newModel(t)
		seedServices(t, m, "a-one")
		openSectionByName(t, m, sectionServices)
		m.screen = screenList
		press(t, m, "d")
		if m.screen != screenConfirm {
			t.Fatalf("d = screen %v, want the confirmation", m.screen)
		}
		helpRoundTrip(t, m, "the remove question")
		press(t, m, "n")
		if m.screen != screenList {
			t.Fatalf("n = screen %v, want the list", m.screen)
		}

		pressNew(t, m)
		typeText(t, m, "changed")
		press(t, m, "?")
		if m.screen != screenForm || !strings.HasSuffix(m.fieldValue("name"), "?") {
			t.Fatalf("? in a text row: screen %v name %q, want it as text", m.screen, m.fieldValue("name"))
		}
		press(t, m, "esc")
		if m.screen != screenLeave {
			t.Fatalf("esc = screen %v, want the leave question", m.screen)
		}
		helpRoundTrip(t, m, "the leave question")
		if m.screen != screenLeave {
			t.Fatalf("screen = %v, want the leave question again", m.screen)
		}
	})

	t.Run("pickers keep ? as search text", func(t *testing.T) {
		m := tickForm(t, 100)
		press(t, m, "enter")
		if !valuePickerOpen(m) {
			t.Fatalf("screen = %v, want the picker", m.screen)
		}
		press(t, m, "?")
		if !valuePickerOpen(m) || m.valuePick.list.Query() != "?" {
			t.Fatalf("screen %v, want ? as search text", m.screen)
		}
	})

	t.Run("log detail", func(t *testing.T) {
		f := newLogFixture(t)
		f.append("cli", "", "op.one", "wiki", "success")
		m := f.model(true, f.localToday())
		press(t, m, "down", "enter")
		if m.screen != screenLogDetail {
			t.Fatalf("enter = screen %v, want the detail", m.screen)
		}
		helpRoundTrip(t, m, "the log detail")
	})
}

// Space ticks in a multiple choice and opens the values of a choice, never another screen.
func TestSpaceTicksOrOpensAChoiceInPlace(t *testing.T) {
	m, _ := toolsModel(t, wikiRegistry(t), nil)
	openSectionByName(t, m, sectionConnections)
	pressNew(t, m)
	for _, label := range []string{"service", effectsLabel, toolListLabel} {
		switch label {
		case effectsLabel:
			selectAccess(t, m, accessEffects)
		case toolListLabel:
			selectAccess(t, m, accessTools)
		}
		focusField(t, m, label)
		press(t, m, " ")
		if label == "service" {
			if !m.kf.form.Open() {
				t.Errorf("space on %s did not open its values:\n%s", label, screenOf(m))
			}
			press(t, m, "esc")
		}
		if m.screen != screenForm || m.fields[m.focus].label != label {
			t.Fatalf("space on %s = screen %v, want the form unchanged", label, m.screen)
		}
	}

	m.screen = screenNav
	press(t, m, "?", " ")
	if got := helpOffset(t, m); got != 0 {
		t.Fatalf("space in the help scrolled to %d", got)
	}

	f := newLogFixture(t)
	f.append("cli", "", "op.one", "wiki", "success")
	logs := f.model(true, f.localToday())
	press(t, logs, "down", " ")
	if logs.screen != screenLogs {
		t.Fatalf("space on a log row = screen %v, want the Logs screen unchanged", logs.screen)
	}
	press(t, logs, "enter")
	if logs.screen != screenLogDetail {
		t.Fatalf("enter on a log row = screen %v, want the detail", logs.screen)
	}
}

func TestTabAndShiftTabCycleThroughTheAreas(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	seedServices(t, m, "a-one")
	// Forward: the tab line, the rows, the fields of the filter bar, the tab line again.
	m.screen = screenNav
	press(t, m, "tab")
	if m.screen != screenList || m.barFocused() {
		t.Fatalf("tab on the tab line = screen %v bar %q, want the rows", m.screen, focusedBarField(m))
	}
	for field, k := range barKinds(m.section) {
		press(t, m, "tab")
		if label, _, _ := m.barField(k); m.screen != screenList || focusedBarField(m) != label {
			t.Fatalf("tab %d in the list = screen %v bar %q, want bar field %q", field+1, m.screen, focusedBarField(m), label)
		}
	}
	press(t, m, "tab")
	if m.screen != screenNav || m.barFocused() {
		t.Fatalf("tab on the last bar field = screen %v bar %q, want the tab line", m.screen, focusedBarField(m))
	}
	// Backward: shift+tab from the rows leads to the tab line, from the first bar field back to the rows.
	m.screen = screenNav
	press(t, m, "shift+tab")
	if m.screen != screenList {
		t.Fatalf("shift+tab on the tab line = screen %v, want the list", m.screen)
	}
	press(t, m, "shift+tab")
	if m.screen != screenNav {
		t.Fatalf("shift+tab in the list = screen %v, want the tab line", m.screen)
	}
	m.screen = screenList
	m.focusBar()
	press(t, m, "shift+tab")
	if m.screen != screenList || m.barFocused() {
		t.Fatalf("shift+tab on the first bar field = screen %v bar %q, want the rows", m.screen, focusedBarField(m))
	}
}

func TestFootersNameTheHelpAndCommandsWhereTheyWork(t *testing.T) {
	flat := func(m *Model) string { return strings.Join(strings.Fields(screenOf(m)), " ") }
	want := func(m *Model, what string, keys ...string) {
		t.Helper()
		view := flat(m)
		for _, key := range keys {
			if key == "? help" && namesHelp(view) {
				continue
			}
			if !strings.Contains(view, key) {
				t.Errorf("%s does not name %q:\n%s", what, key, screenOf(m))
			}
		}
	}

	m, _, _ := knownTargetsModel(t)
	openEntryForm(t, m, sectionConnections, "gh-a")
	openTargetList(t, m)
	want(m, "the target list", ": cmds", "? help")
	press(t, m, "n")
	want(m, "the add menu", ": cmds", "? help")
	press(t, m, "x")
	if strings.Contains(flat(m), "? help") || strings.Contains(flat(m), ": cmds") {
		t.Errorf("the add menu names ? while a line is typed:\n%s", screenOf(m))
	}

	pm := pickerModel(t, &listSource{list: pickPage(group("a"))})
	openPicker(t, pm)
	want(pm, "the target picker", ": cmds", "? help", "enter take", "esc close")

	sm, _, _, _, _ := newStoreModel(t)
	walkSetup(t, sm, stepSummary)
	want(sm, "the setup summary", ": cmds", "? help")

	f := newLogFixture(t)
	f.append("cli", "", "op.one", "wiki", "success")
	lm := f.model(true, f.localToday())
	lm.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	want(lm, "the Logs screen", "1-6 section", ": cmds", "? help", "q quit")
	press(t, lm, "down", "enter")
	want(lm, "the log detail", "1-6 section", ": cmds", "? help")
}

func TestLeftOnTheActivityRowsDoesNotGoBack(t *testing.T) {
	m := sizedModel(heatModel(t, activityLog(t)), 120, 40)
	m.logs.heat = false
	m.logs.setFocus(logFocusRows, false)
	m.screen = screenLogs
	m.setLogTab(logTabTable)
	press(t, m, "left")
	if m.screen != screenLogs || m.logs.focus != logFocusRows {
		t.Fatalf("left on the rows = screen %v focus %v, want the rows unchanged", m.screen, m.logs.focus)
	}
	press(t, m, "esc")
	if m.screen != screenNav {
		t.Fatalf("esc on the rows = screen %v, want the tab line", m.screen)
	}
}

func TestTabLinesWrapAtTheirEnds(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.screen = screenNav
	m.section = sectionOverview
	press(t, m, "left")
	if m.section.area() != area(areaCount-1) {
		t.Fatalf("left on the first area = area %v, want the last", m.section.area())
	}
	press(t, m, "right")
	if m.section.area() != 0 {
		t.Fatalf("right on the last area = area %v, want the first", m.section.area())
	}
}

func TestListsStopAndChoiceListsWrapAtTheirEnds(t *testing.T) {
	t.Run("a list of records stops", func(t *testing.T) {
		m, _, _ := newModel(t)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		// An ungrouped list, so its first entry is its first row.
		m.screen, m.section = screenList, sectionDefaults
		setNames(m, "a-one", "b-two", "c-three")
		press(t, m, "down", "down", "down", "down")
		if name := selectedName(t, m); name != "c-three" {
			t.Fatalf("down past the end selected %q, want the last entry", name)
		}
		m.list.Act(actDown)
		if name := selectedName(t, m); name != "c-three" {
			t.Fatalf("move past the end selected %q, want it to stop", name)
		}
		for range 5 {
			m.list.Act(actUp)
		}
		if name := selectedName(t, m); name != "a-one" {
			t.Fatalf("move past the start selected %q, want it to stop", name)
		}
	})
}

func TestTabNeverMeansBackOrTicking(t *testing.T) {
	src := &listSource{list: pickPage(group("a"), group("b"))}
	m := pickerModel(t, src, "g/a")
	openPicker(t, m)
	pump(t, m, "tab", "tab", "tab")
	if len(m.targetPick.marks) != 0 || m.targetPick == nil {
		t.Fatalf("tab marked %v or closed the picker", m.targetPick.marks)
	}
	pump(t, m, "left")
	if m.targetPick == nil || len(m.targetPick.levels) != 1 {
		t.Fatal("left on the top level closed the picker or changed its level")
	}
}
