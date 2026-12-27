package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

const (
	deletePage, createPage, listPages = "bookstack.pages.delete", "bookstack.pages.create", "bookstack.pages.list"
	shelfPrefix, createShelf          = "bookstack.shelves.*", "bookstack.shelves.create"
)

func limitedTo(tool string, left time.Duration) config.TemporaryTool {
	return config.TemporaryTool{Tool: tool, Until: config.FormatActiveUntil(tuiNow.Add(left))}
}

// openLimits opens the form of the connection "wiki" and the picker of its temporary row.
func openLimits(t *testing.T, m *Model) {
	t.Helper()
	openEntryForm(t, m, sectionConnections, "wiki")
	focusField(t, m, temporaryLabel)
	press(t, m, "enter")
	if !toolPickerOpen(m) {
		t.Fatalf("no picker: screen %v, %s", m.screen, m.fail)
	}
}

// chooseLimit marks tool in the open picker and takes the duration shown as text.
func chooseLimit(t *testing.T, m *Model, tool, text string) {
	t.Helper()
	markTool(t, m, tool)
	press(t, m, "enter")
	takeDuration(t, m, text)
}

func markTool(t *testing.T, m *Model, tool string) {
	t.Helper()
	i := slices.Index(m.valuePick.choices, tool)
	if i < 0 || !m.valuePick.list.Select(choiceID(i)) {
		t.Fatalf("the picker does not list %s", tool)
	}
}

func takeDuration(t *testing.T, m *Model, text string) {
	t.Helper()
	durations, ok := m.modal.(*durationModal)
	if !ok {
		t.Fatalf("no durations are open:\n%s", flat(m))
	}
	for range 20 {
		if item, _ := durations.Current(); len(item.Cells) > 0 && item.Cells[0] == text {
			press(t, m, "enter")
			return
		}
		press(t, m, "down")
	}
	t.Fatalf("no duration %q:\n%s", text, flat(m))
}

// flat is the whole frame as one line of words without colour.
func flat(m *Model) string { return strings.Join(strings.Fields(ansi.Strip(m.render())), " ") }

// limitCell is the limited time the open picker shows for tool.
func limitCell(m *Model, tool string) string {
	return m.valuePick.tools.items[slices.Index(m.valuePick.choices, tool)].Cells[1]
}

// Offering, extending, and ending a tool all go through the row and leave the selection alone, in both modes. The
// duration counts from the save.
func TestAToolIsOfferedExtendedAndEndedFromItsRow(t *testing.T) {
	for _, mode := range []string{accessTools, accessEffects} {
		t.Run(mode, func(t *testing.T) {
			m, path := timedModel(t, config.Connection{})
			if mode == accessEffects {
				m, path = toolsModel(t, wikiRegistry(t), map[string]config.Connection{"wiki": {Service: "wiki", Credential: "reader"}})
			}
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			now := tuiNow
			m.now = func() time.Time { return now }
			was := savedConfig(t, path).Connections["wiki"]
			change := func(text string) config.Connection {
				t.Helper()
				openLimits(t, m)
				chooseLimit(t, m, deletePage, text)
				press(t, m, "ctrl+s")
				now = now.Add(5 * time.Minute)
				got := saveForm(t, m, path)
				if !slices.Equal(got.Tools, was.Tools) || !slices.Equal(got.Effects, was.Effects) {
					t.Errorf("%s changed the selection: %+v", text, got)
				}
				return got
			}
			for _, step := range []struct {
				text string
				span time.Duration
			}{{"10m", 10 * time.Minute}, {"1h", time.Hour}} {
				got := change(step.text).TemporaryTools
				want := []config.TemporaryTool{{Tool: deletePage, Until: config.FormatActiveUntil(now.Add(step.span))}}
				if !slices.Equal(got, want) {
					t.Errorf("%s: %v, want %v", step.text, got, want)
				}
			}
			if got := change("end on saving").TemporaryTools; got != nil {
				t.Errorf("ended: %v", got)
			}
		})
	}
}

func TestACustomDurationIsCheckedInItsDialog(t *testing.T) {
	m, path := timedModel(t, config.Connection{})
	openLimits(t, m)
	chooseLimit(t, m, deletePage, "custom duration")
	typeText(t, m, "0m")
	press(t, m, "enter")
	if view := flat(m); !strings.Contains(view, `"0m" is not a duration`) {
		t.Fatalf("the dialog does not refuse 0m:\n%s", view)
	}
	press(t, m, "backspace", "backspace")
	typeText(t, m, "2H30m")
	press(t, m, "enter")
	if got := limitCell(m, deletePage); got != "2h30m once saved" {
		t.Errorf("cell = %q", got)
	}
	press(t, m, "ctrl+s")
	if got := saveForm(t, m, path).TemporaryTools; !slices.Equal(got, []config.TemporaryTool{limitedTo(deletePage, 150*time.Minute)}) {
		t.Errorf("saved %v", got)
	}
}

// The picker tells every state apart in text, at 80 columns too.
func TestThePickerTellsTheStatesApart(t *testing.T) {
	entries := []config.TemporaryTool{limitedTo(deletePage, 13*time.Minute), limitedTo(shelfPrefix, 26*time.Hour)}
	want := map[string][]string{"en": {"13m left", "⊘ blocked", "always offered", "1d2h left by"},
		"de": {"noch 13m", "⊘ blockiert", "dauerhaft", "noch 1d2h über"}}
	eachLanguage(t, func(t *testing.T) {
		m, _ := timedModel(t, config.Connection{BlockedTools: []string{createPage}, TemporaryTools: entries})
		openLimits(t, m)
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		texts := want[string(uiLang)]
		for tool, text := range map[string]string{deletePage: texts[0], createPage: texts[1], listPages: texts[2],
			createShelf: texts[3] + " " + shelfPrefix, "bookstack.pages.get": ""} {
			if got := limitCell(m, tool); got != text {
				t.Errorf("%s reads %q, want %q", tool, got, text)
			}
		}
		if view := flat(m); !strings.Contains(view, "Delete a BookStack page "+texts[0]) || !strings.Contains(view, texts[1]) {
			t.Errorf("at 80 columns the states are cut:\n%s", ansi.Strip(m.render()))
		}
		markTool(t, m, createShelf)
		if view := flat(m); !strings.Contains(view, strings.Fields(texts[3])[0]) || !strings.Contains(m.limitInfo(createShelf), shelfPrefix) {
			t.Errorf("the entry of the prefix is not named:\n%s", view)
		}
	})
}

// What offers the tool is what a change is made to, so a tool of a prefix changes the entry of the prefix.
func TestAChangeOfAToolOfAPrefixIsMadeToThePrefix(t *testing.T) {
	m, path := timedModel(t, config.Connection{TemporaryTools: []config.TemporaryTool{limitedTo(shelfPrefix, time.Minute)}})
	openLimits(t, m)
	markTool(t, m, createShelf)
	press(t, m, "enter")
	if view := flat(m); !strings.Contains(view, "═ "+shelfPrefix+" ═") && !strings.Contains(view, "─ "+shelfPrefix+" ─") {
		t.Errorf("the durations do not name the entry:\n%s", view)
	}
	takeDuration(t, m, "4h")
	if got := limitCell(m, "bookstack.shelves.get"); got != "4h once saved by "+shelfPrefix {
		t.Errorf("another tool of the prefix reads %q", got)
	}
	press(t, m, "ctrl+s")
	if got := saveForm(t, m, path).TemporaryTools; !slices.Equal(got, []config.TemporaryTool{limitedTo(shelfPrefix, 4*time.Hour)}) {
		t.Errorf("saved %v", got)
	}
}

func TestAnAlwaysOfferedToolTakesNoLimit(t *testing.T) {
	m, _ := timedModel(t, config.Connection{})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openLimits(t, m)
	markTool(t, m, listPages)
	press(t, m, "enter")
	if _, open := m.modal.(*durationModal); open || !strings.Contains(flat(m), "This tool is always offered") {
		t.Fatalf("no reason is shown:\n%s", flat(m))
	}
	press(t, m, "down")
	if strings.Contains(flat(m), "This tool is always offered") {
		t.Error("the reason stays for another tool")
	}
}

// Ticking a tool with a limited time offers it for good: its limit ends with the save, the picker says so, and a
// block stays as long as nothing is ticked.
func TestTickingALimitedToolEndsItsLimit(t *testing.T) {
	m, path := timedModel(t, config.Connection{BlockedTools: []string{createPage},
		TemporaryTools: []config.TemporaryTool{limitedTo(deletePage, time.Hour), limitedTo(createPage, time.Hour)}})
	openEntryForm(t, m, sectionConnections, "wiki")
	focusField(t, m, toolListLabel)
	press(t, m, "enter")
	if got := limitCell(m, createPage); got != "1h0m left, ⊘ blocked" {
		t.Errorf("a blocked tool with a limited time reads %q", got)
	}
	if got := limitCell(m, listPages); got != "" {
		t.Errorf("an offered tool reads %q", got)
	}
	markTool(t, m, deletePage)
	press(t, m, " ")
	if got := limitCell(m, deletePage); !strings.HasPrefix(got, "limit ends on saving") {
		t.Errorf("the ticked tool reads %q", got)
	}
	press(t, m, "esc", "d")
	if got := m.temporarySummary(*m.field(temporaryLabel)); m.screen != screenForm || strings.Contains(got, "limit ends") {
		t.Errorf("after the ticks were discarded on screen %v the row reads %q", m.screen, got)
	}
	press(t, m, "enter")
	markTool(t, m, deletePage)
	press(t, m, " ", "ctrl+s")
	if got := m.temporarySummary(*m.field(temporaryLabel)); !strings.Contains(got, deletePage+" limit ends on saving") {
		t.Errorf("the row reads %q", got)
	}
	got := saveForm(t, m, path)
	if !slices.Contains(got.Tools, deletePage) || !slices.Equal(got.TemporaryTools, []config.TemporaryTool{limitedTo(createPage, time.Hour)}) ||
		!slices.Equal(got.BlockedTools, []string{createPage}) {
		t.Errorf("saved %+v", got)
	}
}

// Back asks for a change that was not kept, and an undone one leaves the form as it was.
func TestLimitsAreKeptUndoneAndDiscarded(t *testing.T) {
	m, _ := timedModel(t, config.Connection{TemporaryTools: []config.TemporaryTool{limitedTo(deletePage, time.Hour)}})
	openLimits(t, m)
	chooseLimit(t, m, deletePage, "end on saving")
	if got := limitCell(m, deletePage); got != "ends on saving" {
		t.Errorf("cell = %q", got)
	}
	press(t, m, "esc")
	if m.screen != screenLeave {
		t.Fatalf("screen %v, want the leave question", m.screen)
	}
	press(t, m, "esc")
	if !toolPickerOpen(m) || limitCell(m, deletePage) != "ends on saving" {
		t.Fatal("the picker did not come back with its change")
	}
	chooseLimit(t, m, deletePage, "undo the change")
	press(t, m, "esc")
	if m.screen != screenForm || m.modal != nil || m.formDirty() {
		t.Errorf("screen %v, changed %v, want the unchanged form", m.screen, m.formDirty())
	}
}

func TestLimitsAreChosenWithTheMouse(t *testing.T) {
	m, path := timedModel(t, config.Connection{TemporaryTools: []config.TemporaryTool{limitedTo(deletePage, time.Hour)}})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	openEntryForm(t, m, sectionConnections, "wiki")
	focusField(t, m, temporaryLabel)
	clickTarget(t, m, formTarget(t, m, formFieldItem+temporaryLabel))
	if !toolPickerOpen(m) {
		t.Fatal("a click on the row opened no picker")
	}
	item := string(choiceID(slices.Index(m.valuePick.choices, deletePage)))
	doubleClick(t, func() { clickItem(t, m, item) })
	if _, open := m.modal.(*durationModal); !open {
		t.Fatalf("a double click opened no durations:\n%s", flat(m))
	}
	doubleClick(t, func() { clickItem(t, m, "2") })
	clickOn(t, m, "keep")
	if got := saveForm(t, m, path).TemporaryTools; !slices.Equal(got, []config.TemporaryTool{limitedTo(deletePage, 30*time.Minute)}) {
		t.Errorf("saved %v", got)
	}
}

// The time that is left in the open picker follows the clock, and an end that has passed leaves nothing.
func TestTheOpenPickerFollowsTheClock(t *testing.T) {
	m, _ := timedModel(t, config.Connection{TemporaryTools: []config.TemporaryTool{limitedTo(deletePage, 10*time.Minute)}})
	openLimits(t, m)
	for past, want := range map[time.Duration]string{4 * time.Minute: "6m left", 10 * time.Minute: ""} {
		m.now = func() time.Time { return tuiNow.Add(past) }
		m.valuePick.tools.drawn = time.Time{}
		m.render()
		if got := limitCell(m, deletePage); got != want {
			t.Errorf("after %s: %q, want %q", past, got, want)
		}
	}
}

// The list and the pane name the tools that run with their time, which follows the clock without a reload. A tool
// whose end has passed is not named, nor is one of a connection that is off.
func TestListAndPaneNameTheToolsThatRun(t *testing.T) {
	entries := []config.TemporaryTool{limitedTo(shelfPrefix, 26*time.Hour), limitedTo(deletePage, 13*time.Minute)}
	m, _ := timedModel(t, config.Connection{TemporaryTools: entries})
	openSectionByName(t, m, sectionConnections)
	facts := func(tab detailTab) string {
		return strings.Join(factLines(m.detailFacts("wiki", tab), 60, m.logText), "\n")
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if view := flat(m); !strings.Contains(view, "active · 5 tools 13m to 1d2h left") {
		t.Errorf("list at 80 columns:\n%s", view)
	}
	for _, tab := range []detailTab{tabOverview, tabDetails} {
		if got := facts(tab); !strings.Contains(got, "Temporary:") || !strings.Contains(got, deletePage) ||
			!strings.Contains(got, "13m left, until ") || strings.Index(got, deletePage) > strings.Index(got, shelfPrefix) {
			t.Errorf("tab %d:\n%s", tab, got)
		}
	}
	if raw := strings.Join(m.rawLines("wiki"), "\n"); !strings.Contains(raw, "temporary_tools:") {
		t.Errorf("raw:\n%s", raw)
	}

	m.now = func() time.Time { return tuiNow.Add(13 * time.Minute) }
	if view, pane := flat(m), facts(tabOverview); !strings.Contains(view, "active · 4 tools 1d1h left") || strings.Contains(pane, deletePage) {
		t.Errorf("after the first end:\n%s\n%s", view, pane)
	}
	conn := m.cfg.Connections["wiki"]
	conn.Disabled = true
	m.cfg.Connections["wiki"] = conn
	if view := flat(m); strings.Contains(view, "4 tools") {
		t.Errorf("a disabled connection names tools it does not offer:\n%s", view)
	}
}

// A person's save of a limited tool approves the connection in one step. An entry written into the file, before the
// form opened or meanwhile, stays open, and so does the connection with it, whatever else the form saves.
func TestSavingALimitApprovesOnlyThePersonsChange(t *testing.T) {
	const passphrase = "correct horse battery staple"
	for _, foreign := range []string{"none", "before", "meanwhile"} {
		dir := filepath.Join(t.TempDir(), "qconnect")
		_, _, v := newApprovalFixture(t, dir, passphrase)
		path := filepath.Join(dir, "config.yaml")
		store, cfg := config.NewStore(path, wikiRegistry(t)), savedConfig(t, path)
		if _, err := approval.Approve(cfg, v, nil); err != nil {
			t.Fatal(err)
		}
		tamper := func(when string) {
			if foreign != when {
				return
			}
			conn := cfg.Connections["personal"]
			conn.TemporaryTools = []config.TemporaryTool{{Tool: createPage, Until: config.FormatActiveUntil(time.Now().Add(time.Hour))}}
			cfg.Connections["personal"] = conn
			mustNoError(t, store.Save(cfg))
		}
		tamper("before")
		m := openApprovalModel(t, store, dir)
		openEntryForm(t, m, sectionConnections, "personal")
		focusField(t, m, temporaryLabel)
		press(t, m, "enter")
		chooseLimit(t, m, deletePage, "10m")
		press(t, m, "ctrl+s")
		tamper("meanwhile")
		pump(t, m, "ctrl+s")
		unlockWithAdmin(t, m, passphrase)
		if foreign == "meanwhile" {
			if m.screen != screenForm || m.fail == "" {
				t.Fatalf("a file changed meanwhile was overwritten: screen %v", m.screen)
			}
			pump(t, m, "ctrl+s")
		}
		if m.fail != "" || !slices.Contains(m.cfg.Connections["personal"].RunningTools(time.Now()), deletePage) {
			t.Fatalf("foreign %s: not saved: %s", foreign, m.fail)
		}
		if got := isApproved(t, dir, passphrase, m.cfg, "personal"); got != (foreign == "none") {
			t.Errorf("foreign %s: approved %v, status %q", foreign, got, m.said())
		}
	}
}

// unlockWithAdmin types the passphrase of the admin dialog; the save it starts may still be refused.
func unlockWithAdmin(t *testing.T, m *Model, passphrase string) {
	t.Helper()
	if m.screen != screenAdminAuth {
		t.Fatalf("screen = %v, want the admin passphrase dialog", m.screen)
	}
	typeText(t, m, passphrase)
	pump(t, m, "enter")
}

// Tool IDs carry their provider, so no change and no entry survives another provider.
func TestAnotherProviderDropsTheLimits(t *testing.T) {
	m, _ := timedModel(t, config.Connection{TemporaryTools: []config.TemporaryTool{limitedTo(deletePage, time.Hour)}})
	mustNoError(t, m.cfg.SetService("bot", config.Service{Provider: "telegram"}))
	openLimits(t, m)
	chooseLimit(t, m, createPage, "10m")
	press(t, m, "ctrl+s")
	focusField(t, m, providerLabel)
	selectChoice(t, m, "telegram")
	if got := m.temporarySummary(*m.field(temporaryLabel)); got != emptyValue(wordNone) {
		t.Errorf("the row reads %q", got)
	}
	cfg := m.cfg.Clone()
	mustNoError(t, m.apply(cfg, "wiki"))
	if got := cfg.Connections["wiki"].TemporaryTools; got != nil {
		t.Errorf("saved %v", got)
	}
}

// Each part of the flow opens a help page of its own, from the dialog with the input too.
func TestTheLimitsHaveHelp(t *testing.T) {
	m, _ := timedModel(t, config.Connection{})
	openLimits(t, m)
	markTool(t, m, deletePage)
	for _, step := range []struct {
		id   string
		next func()
	}{
		{helpChooseTemporary, func() { press(t, m, "enter") }},
		{helpChooseDuration, func() { takeDuration(t, m, "custom duration") }},
		{dialogHelp(tLimitCustomTitle), func() {}},
	} {
		if got := m.helpScreens()[0]; got != step.id {
			t.Errorf("screen ID %q, want %q", got, step.id)
		}
		press(t, m, "f9")
		if !helpOpen(m) || !strings.Contains(flat(m), "Tools for a limited time") {
			t.Errorf("%s: no help page:\n%s", step.id, flat(m))
		}
		press(t, m, "esc")
		step.next()
	}
}
