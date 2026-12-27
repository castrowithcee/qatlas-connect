package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider/github"
	"github.com/castrowithcee/qatlas-connect/internal/provider/todoist"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// toolPickerOpen reports whether the tool picker stands over the form.
func toolPickerOpen(m *Model) bool { return valuePickerOpen(m) && m.valuePick.tools != nil }

// toolRow names the marked row of the open tool picker: a tool by its ID, "group:" and the title of a group
// row, "effect:" and the effect of a tick row, or "all" for the row of all.
func toolRow(m *Model) string {
	p := m.valuePick
	if choice, ok := p.selected(); ok {
		return choice
	}
	if effect, ok := p.list.SelectedTickRow(); ok {
		return "effect:" + effect
	}
	if key, ok := p.list.SelectedGroup(); ok {
		return "group:" + p.tools.groups[key].Title
	}
	return "all"
}

func isToolRow(row string) bool { return row != "all" && !strings.Contains(row, ":") }

// pickerText is what the open picker's list holds, drawn wide enough for every cell and without colour, so a
// test reads the rows apart from the frame and the screen behind it.
func pickerText(m *Model) string {
	view, _ := m.valuePick.list.View(styles.Styles, 300, 600)
	return ansi.Strip(view)
}

// moveTo moves the cursor of the tool picker down to the first row want accepts.
func moveTo(t *testing.T, m *Model, want func(string) bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if want(toolRow(m)) {
			return
		}
		press(t, m, "down")
	}
	t.Fatal("the picker has no such row")
}

// cursorTo moves the cursor of the tool picker to the named row, which has to be shown.
func cursorTo(t *testing.T, m *Model, row string) {
	t.Helper()
	moveTo(t, m, func(r string) bool { return r == row })
}

// rowKey is the key of the group row titled title in the open tool picker.
func rowKey(t *testing.T, m *Model, title string) string {
	t.Helper()
	for key, group := range m.valuePick.tools.groups {
		if group.Title == title {
			return key
		}
	}
	t.Fatalf("no group %q", title)
	return ""
}

// ticked is the tools the open tool picker has ticked.
func ticked(m *Model) map[string]bool {
	out := map[string]bool{}
	for _, id := range m.valuePick.list.Ticked() {
		out[m.valuePick.choice(id)] = true
	}
	return out
}

// clickItem clicks the middle of the target of the open picker that names item, the kit's reference of a row
// or a tick box.
func clickItem(t *testing.T, m *Model, item string) {
	t.Helper()
	m.render()
	for _, target := range m.modalTargets {
		if target.Item == item {
			clickAt(t, m, target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y)
			return
		}
	}
	t.Fatalf("no target %q", item)
}

// groupedPicker opens the tool picker of a new-style GitHub connection, ready for typing, at the given size.
func groupedPicker(t *testing.T, width int) (*Model, string, *capability.Registry) {
	t.Helper()
	reg := capability.NewRegistry()
	if err := github.Register(reg); err != nil {
		t.Fatal(err)
	}
	m, path := toolsModel(t, reg, map[string]config.Connection{"repo": {Service: "wiki", Credential: "reader",
		Target: "repos/octo-org/example"}})
	m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	openEntryForm(t, m, sectionConnections, "repo")
	focusField(t, m, accessLabel)
	selectChoice(t, m, accessTools)
	focusField(t, m, toolListLabel)
	press(t, m, "enter")
	if !toolPickerOpen(m) || len(m.valuePick.tools.groups) < 2 {
		t.Fatalf("the GitHub tool list did not open the grouped picker (screen %v): %s", m.screen, m.fail)
	}
	return m, path, reg
}

func githubToolIDs(t *testing.T, m *Model) []string {
	t.Helper()
	metadata, _ := m.cfg.ProviderMetadata("github")
	ids := make([]string, 0, len(metadata.Tools))
	for _, tool := range metadata.Tools {
		ids = append(ids, tool.ID)
	}
	return ids
}

// effectSplit returns, for one effect of the GitHub picker, its tools that a tick row reaches and its listed
// only ones.
func effectSplit(t *testing.T, m *Model, effect config.Effect) (open, listed []string) {
	t.Helper()
	metadata, _ := m.cfg.ProviderMetadata("github")
	for _, tool := range metadata.Tools {
		switch {
		case tool.Effect != effect:
		case tool.RequiresToolAllowList:
			listed = append(listed, tool.ID)
		default:
			open = append(open, tool.ID)
		}
	}
	return open, listed
}

// effectWithListedTool finds an effect that has both kinds of tools.
func effectWithListedTool(t *testing.T, m *Model) config.Effect {
	t.Helper()
	for _, effect := range config.Effects() {
		if open, listed := effectSplit(t, m, effect); len(open) > 0 && len(listed) > 0 {
			return effect
		}
	}
	t.Fatal("no effect with a listed only tool")
	return ""
}

// The groups start folded with the row of all and the tick rows above them; right opens the group under the
// cursor and left on one of its tools folds it again.
func TestTheToolPickerStartsFoldedAndFoldsWithLeftRight(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	view := pickerText(m)
	if strings.Contains(view, "github.issues.") || !strings.Contains(view, "▸ ") || strings.Contains(view, "▾ ") ||
		!strings.Contains(view, "all (") {
		t.Fatalf("the groups do not start folded under the row of all:\n%s", view)
	}
	if toolRow(m) != "all" {
		t.Fatalf("the picker starts on %q, want the row of all", toolRow(m))
	}
	moveTo(t, m, func(r string) bool { return strings.HasPrefix(r, "group:") })
	group := toolRow(m)
	press(t, m, "right")
	if view = pickerText(m); !strings.Contains(view, "▾ ") || !strings.Contains(view, "github.") {
		t.Fatalf("right did not open the group under the cursor:\n%s", view)
	}
	press(t, m, "down")
	if !isToolRow(toolRow(m)) {
		t.Fatalf("down from the open group marks %q, want its first tool", toolRow(m))
	}
	press(t, m, "left")
	if view = pickerText(m); strings.Contains(view, "▾ ") || toolRow(m) != group {
		t.Fatalf("left on a tool did not fold its group and mark it (%q):\n%s", toolRow(m), view)
	}
}

// The box of a group steps it, the row of all ticks every tool, and while a search is typed both act on the
// tools it shows only; a search shows a tool of a folded group under its group.
func TestAGroupAndTheRowOfAllTickTheShownToolsOnly(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	key := rowKey(t, m, "Actions")
	members := 0
	for _, group := range m.valuePick.tools.rowOf {
		if group == key {
			members++
		}
	}
	cursorTo(t, m, "group:Actions")
	press(t, m, " ")
	if got := ticked(m); len(got) != members || len(m.pickerMarks) != members {
		t.Fatalf("the group ticked %d tools (marks %d), want its %d", len(got), len(m.pickerMarks), members)
	}
	press(t, m, " ")
	if len(m.pickerMarks) != 0 {
		t.Fatalf("a second space left %d ticks", len(m.pickerMarks))
	}
	cursorTo(t, m, "all")
	press(t, m, " ")
	if got := len(m.pickerMarks); got != len(githubToolIDs(t, m)) {
		t.Fatalf("the row of all ticked %d tools", got)
	}
	press(t, m, " ")
	if len(m.pickerMarks) != 0 {
		t.Fatal("the row of all left ticks")
	}

	typeText(t, m, "workflow-files.get")
	if view := pickerText(m); !strings.Contains(view, "github.workflow-files.get") || !strings.Contains(view, "Actions") {
		t.Fatalf("the search does not show the tool under its folded group:\n%s", view)
	}
	cursorTo(t, m, "group:Actions")
	press(t, m, " ")
	if !reflect.DeepEqual(m.pickerMarks, map[string]bool{"github.workflow-files.get": true}) {
		t.Fatalf("the group within a search ticked %v, want only the shown tool", m.pickerMarks)
	}
	press(t, m, " ")
	cursorTo(t, m, "all")
	press(t, m, " ")
	if !reflect.DeepEqual(m.pickerMarks, map[string]bool{"github.workflow-files.get": true}) {
		t.Fatalf("the row of all within a search ticked %v, want only the shown tool", m.pickerMarks)
	}
}

// The tick rows stand under the row of all and above the groups, one per effect in the order of the effects,
// each with the number of its tools.
func TestTickRowsStandBetweenTheRowOfAllAndTheGroups(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	var rows []string
	press(t, m, "down")
	for strings.HasPrefix(toolRow(m), "effect:") {
		rows = append(rows, strings.TrimPrefix(toolRow(m), "effect:"))
		press(t, m, "down")
	}
	var want []string
	for _, effect := range config.Effects() {
		if open, listed := effectSplit(t, m, effect); len(open)+len(listed) > 0 {
			want = append(want, string(effect))
		}
	}
	if !reflect.DeepEqual(rows, want) || !strings.HasPrefix(toolRow(m), "group:") {
		t.Fatalf("tick rows %v, then %q; want %v, then the groups", rows, toolRow(m), want)
	}
	open, listed := effectSplit(t, m, config.EffectRead)
	if view := pickerText(m); !strings.Contains(view, fmt.Sprintf("[ ] read (%d)", len(open)+len(listed))) {
		t.Fatalf("no tick row with its count:\n%s", view)
	}
}

// A tick row never ticks a tool that requires a tools list: not by space, not by a click on its box, not by
// the key of the key line and not when it comes back to the partial selection; unticking the row clears
// such a tool too. The tool's own box ticks it, and the row of all and a group tick it as well.
func TestATickRowNeverTicksAListedOnlyTool(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	effect := effectWithListedTool(t, m)
	open, listed := effectSplit(t, m, effect)
	row := "effect:" + string(effect)
	only := func(want []string) {
		t.Helper()
		got := map[string]bool{}
		for _, tool := range want {
			got[tool] = true
		}
		if !reflect.DeepEqual(m.pickerMarks, got) {
			t.Fatalf("ticks %v, want %v", m.pickerMarks, want)
		}
	}
	for _, way := range []string{"space", "box", "key line"} {
		cursorTo(t, m, row)
		switch way {
		case "space":
			press(t, m, " ")
		case "box":
			clickItem(t, m, "\x00t\x00r"+string(effect))
		case "key line":
			clickOn(t, m, "space toggle")
		}
		only(open)
		press(t, m, " ")
		only(nil)
	}

	assertTickRowStepsPastAListedOnlyTool(t, m, row, open, listed, only)

	cursorTo(t, m, "all")
	press(t, m, " ")
	if !m.pickerMarks[listed[0]] {
		t.Fatal("the row of all did not tick a listed only tool")
	}
	press(t, m, " ")
	group := m.valuePick.tools.groups[m.valuePick.tools.rowOf[listed[0]]].Title
	cursorTo(t, m, "group:"+group)
	press(t, m, " ")
	if !m.pickerMarks[listed[0]] {
		t.Fatal("its group did not tick a listed only tool")
	}
}

// assertTickRowStepsPastAListedOnlyTool ticks a listed only tool and one other by their boxes, which makes the
// row partial: it steps to all it may tick, then to none, the listed only tool included, and back to the
// partial selection without it. only requires the ticks.
func assertTickRowStepsPastAListedOnlyTool(t *testing.T, m *Model, row string, open, listed []string, only func([]string)) {
	typeText(t, m, listed[0])
	cursorTo(t, m, listed[0])
	press(t, m, " ")
	press(t, m, "backspace")
	for range listed[0] {
		press(t, m, "backspace")
	}
	typeText(t, m, open[0])
	cursorTo(t, m, open[0])
	press(t, m, " ")
	for range open[0] {
		press(t, m, "backspace")
	}
	only([]string{listed[0], open[0]})
	cursorTo(t, m, row)
	press(t, m, " ")
	only(append([]string{listed[0]}, open...))
	press(t, m, " ")
	only(nil)
	press(t, m, " ")
	only([]string{open[0]})
	press(t, m, " ", " ")
	only(nil)
}

// While a search is typed a tick row ticks the tools it shows only, and counts all tools of its effect.
func TestASearchNarrowsATickRowToTheShownTools(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	open, listed := effectSplit(t, m, config.EffectRead)
	typeText(t, m, "github.issues.get")
	cursorTo(t, m, "effect:read")
	press(t, m, " ")
	if !reflect.DeepEqual(m.pickerMarks, map[string]bool{"github.issues.get": true}) {
		t.Fatalf("ticks = %v, want only the shown tool", m.pickerMarks)
	}
	if view := pickerText(m); !strings.Contains(view, fmt.Sprintf("read (%d)", len(open)+len(listed))) {
		t.Fatalf("the tick row does not count all tools of its effect:\n%s", view)
	}
}

// Space ticks while a search is typed, and esc clears the search before it leaves, asking first where ticks
// changed; discarding leaves the row as it was.
func TestEscClearsTheSearchFirstAndThenAsksForChangedTicks(t *testing.T) {
	m, _, _ := groupedPicker(t, 100)
	typeText(t, m, "github.issues.get")
	press(t, m, "space")
	if q := m.valuePick.list.Query(); q != "github.issues.get" || !m.pickerMarks["github.issues.get"] {
		t.Fatalf("space typed into the search %q or did not tick: %v", q, m.pickerMarks)
	}
	press(t, m, "esc")
	if !toolPickerOpen(m) || m.valuePick.list.Query() != "" {
		t.Fatalf("the first esc did not clear the search: open %v query %q", toolPickerOpen(m), m.valuePick.list.Query())
	}
	press(t, m, "esc")
	if m.screen != screenLeave {
		t.Fatalf("esc on changed ticks did not ask: screen %v", m.screen)
	}
	press(t, m, "d")
	if got := m.fieldValue(toolListLabel); got != "" || m.screen != screenForm || m.modal != nil {
		t.Fatalf("the ticks survived: %q on screen %v", got, m.screen)
	}
}

// The save key and enter on a tool keep the ticks; the tools are saved in the order of the provider.
func TestTheToolPickerSavesTheSameListAsTheFlatOrder(t *testing.T) {
	m, path, reg := groupedPicker(t, 100)
	typeText(t, m, "github.issues.get")
	press(t, m, " ")
	for range "github.issues.get" {
		press(t, m, "backspace")
	}
	cursorTo(t, m, "group:Actions")
	press(t, m, " ", "ctrl+s")
	want := map[string]bool{"github.issues.get": true}
	metadata, _ := m.cfg.ProviderMetadata("github")
	grouping := config.GroupTools(metadata, githubToolIDs(t, m), "")
	for _, group := range grouping.Groups {
		if group.Title == "Actions" {
			for _, tool := range grouping.Members[group.ID] {
				want[tool] = true
			}
		}
	}
	if m.modal != nil {
		t.Fatal("the save key did not keep the ticks")
	}
	pump(t, m, "ctrl+s")
	if m.fail != "" {
		t.Fatalf("save failed: %s", m.fail)
	}
	var expected []string
	for _, id := range githubToolIDs(t, m) {
		if want[id] {
			expected = append(expected, id)
		}
	}
	if got := savedTools(t, path, reg, "repo"); !reflect.DeepEqual(got, expected) || len(got) < 2 {
		t.Fatalf("saved tools = %v, want %v", got, expected)
	}
}

// A provider without groups of its own is grouped by resource.
func TestAProviderWithoutGroupsIsGroupedByResource(t *testing.T) {
	reg := capability.NewRegistry()
	if err := todoist.Register(reg); err != nil {
		t.Fatal(err)
	}
	m, _ := toolsModel(t, reg, map[string]config.Connection{"route": {Service: "wiki", Credential: "reader", Target: "*"}})
	openEntryForm(t, m, sectionConnections, "route")
	focusField(t, m, accessLabel)
	selectChoice(t, m, accessTools)
	focusField(t, m, toolListLabel)
	press(t, m, "enter")
	if !toolPickerOpen(m) || !strings.Contains(pickerText(m), "tasks (") {
		t.Fatalf("a provider without groups did not get a picker grouped by resource:\n%s", screenOf(m))
	}
}

// The tools row sums up what the tick rows ticked: the count and the effects, also when the form opens again.
func TestTheToolsRowSummarisesCountAndEffects(t *testing.T) {
	m, path, reg := groupedPicker(t, 100)
	open, _ := effectSplit(t, m, config.EffectRead)
	openCreate, _ := effectSplit(t, m, config.EffectCreate)
	cursorTo(t, m, "effect:read")
	press(t, m, " ")
	cursorTo(t, m, "effect:create")
	press(t, m, " ", "ctrl+s")
	want := fmt.Sprintf("%d of %d · read, create", len(open)+len(openCreate), len(githubToolIDs(t, m)))
	if view := sectionViews(m); !strings.Contains(view, want) {
		t.Fatalf("form lacks %q:\n%s", want, view)
	}
	pump(t, m, "ctrl+s")
	if m.fail != "" {
		t.Fatalf("save failed: %s", m.fail)
	}
	if got := len(savedTools(t, path, reg, "repo")); got != len(open)+len(openCreate) {
		t.Fatalf("saved %d tools", got)
	}
	openEntryForm(t, m, sectionConnections, "repo")
	if view := sectionViews(m); !strings.Contains(view, want) {
		t.Fatalf("reopened form lacks %q:\n%s", want, view)
	}
}

// groupedRegistry registers a provider "fake" with two groups and one tool in each, with the titles given.
func groupedRegistry(t *testing.T, groupTitle, toolTitle string) *capability.Registry {
	t.Helper()
	reg := capability.NewRegistry()
	if err := reg.RegisterProvider(config.ProviderMetadata{ID: "fake", Name: "Fake",
		Groups: []config.ToolGroup{{ID: "one", Title: groupTitle}, {ID: "two", Title: "Two"}}}, nil); err != nil {
		t.Fatal(err)
	}
	var operations []capability.Operation
	for _, group := range []string{"one", "two"} {
		operations = append(operations, capability.Operation{
			Descriptor: capability.Descriptor{ID: "fake." + group + ".get", Version: 1, Provider: "fake", Group: group,
				Title: toolTitle, Description: "Get a thing",
				Risk: capability.Risk{Effect: capability.EffectRead, Idempotency: capability.IdempotencySafe,
					Confirmation: capability.ConfirmationNone, DataSensitivity: "test"},
				InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)},
			Handler: func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
				return nil, nil
			}})
	}
	if err := reg.Register("fake", operations...); err != nil {
		t.Fatal(err)
	}
	return reg
}

// Titles of tools and groups are the provider's: their control characters never reach the terminal.
func TestToolAndGroupTitlesAreDrawnHarmless(t *testing.T) {
	m, _ := toolsModel(t, groupedRegistry(t, "evil\x1b]52;c;eA==\x07group", "bad\x1b[2Jtitle"),
		map[string]config.Connection{"route": {Service: "wiki", Credential: "reader", Tools: []string{}}})
	openEntryForm(t, m, sectionConnections, "route")
	focusField(t, m, toolListLabel)
	press(t, m, "enter")
	if !toolPickerOpen(m) {
		t.Fatalf("the picker did not open: %q", m.fail)
	}
	press(t, m, "down", "down", "right")
	view := m.render()
	if strings.Contains(view, "\x1b]52") || strings.Contains(view, "\x07") || strings.Contains(view, "\x1b[2J") {
		t.Fatalf("the control characters of a title reach the terminal:\n%q", view)
	}
	if text := pickerText(m); !strings.Contains(text, "evil�]52;c;eA==�group") || !strings.Contains(text, "bad�[2Jtitle") {
		t.Errorf("the titles are not drawn with their control characters replaced:\n%s", text)
	}
}

// The picker stands over the form where it fits and fills the workspace where it does not, at every size the
// editor supports, for a grouped provider, a flat one and a list without any tool.
func TestTheToolPickerFitsEverySize(t *testing.T) {
	open := map[string]func(t *testing.T) *Model{
		"grouped": func(t *testing.T) *Model { m, _, _ := groupedPicker(t, 100); return m },
		"flat": func(t *testing.T) *Model {
			m, _ := toolsModel(t, guardedRegistry(t), map[string]config.Connection{"route": {Service: "wiki", Credential: "reader", Tools: []string{}}})
			openEntryForm(t, m, sectionConnections, "route")
			focusField(t, m, toolListLabel)
			press(t, m, "enter")
			return m
		},
		"empty": func(t *testing.T) *Model {
			m, _ := toolsModel(t, guardedRegistry(t), map[string]config.Connection{"route": {Service: "wiki", Credential: "reader",
				Tools: []string{"guarded.items.send"}}})
			openEntryForm(t, m, sectionConnections, "route")
			focusField(t, m, blockedLabel)
			press(t, m, "enter")
			return m
		},
	}
	for name, build := range open {
		for _, size := range [][2]int{{minimumWidth, minimumHeight}, {59, 19}, {80, 24}, {150, 42}} {
			m := build(t)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := screenOf(m)
			assertViewFits(t, m.render(), size[0], size[1])
			if !toolPickerOpen(m) || !strings.Contains(view, "esc cancel") || strings.Contains(view, "Resize terminal") || m.fail != "" {
				t.Errorf("%s at %dx%d (%q):\n%s", name, size[0], size[1], m.fail, view)
			}
		}
	}
}

// The picker groups the tools by the provider's groups in their order, else by the resource segment of the
// ID in alphabetical order, with the tools the provider no longer registers in a last group of their own; a
// single resource stays flat.
func TestToolGroupsDeriveFromTheResourceSegment(t *testing.T) {
	tools := func(ids ...string) []config.ToolMetadata {
		var out []config.ToolMetadata
		for _, id := range ids {
			out = append(out, config.ToolMetadata{ID: id})
		}
		return out
	}
	cases := []struct {
		name     string
		metadata config.ProviderMetadata
		choices  []string
		want     []string
		members  map[string][]string
	}{
		{"plain", config.ProviderMetadata{ID: "todoist", Tools: tools("todoist.task.get", "todoist.project.list", "todoist.task.add")},
			[]string{"todoist.task.get", "todoist.project.list", "todoist.task.add"}, []string{"project", "task"}, nil},
		{"two-part id", config.ProviderMetadata{ID: "infomaniak.drive", Tools: tools("infomaniak.drive.files.get", "infomaniak.drive.search.list", "infomaniak.drive.files.list")},
			[]string{"infomaniak.drive.files.get", "infomaniak.drive.search.list", "infomaniak.drive.files.list"}, []string{"files", "search"}, nil},
		{"unregistered", config.ProviderMetadata{ID: "todoist", Tools: tools("todoist.task.get", "todoist.project.list")},
			[]string{"todoist.task.get", "todoist.project.list", "todoist.gone.x"}, []string{"project", "task", "Not registered"},
			map[string][]string{config.UnlistedToolGroup: {"todoist.gone.x"}}},
		{"explicit groups", config.ProviderMetadata{ID: "todoist", Groups: []config.ToolGroup{{ID: "z", Title: "Z"}, {ID: "a", Title: "A"}},
			Tools: []config.ToolMetadata{{ID: "todoist.task.get", Group: "z"}, {ID: "todoist.project.list", Group: "a"}}},
			[]string{"todoist.task.get", "todoist.project.list"}, []string{"Z", "A"}, nil},
	}
	for _, c := range cases {
		g := config.GroupTools(c.metadata, c.choices, tr(tToolGroupNotRegistered))
		var titles []string
		all := 0
		if g != nil {
			for _, group := range g.Groups {
				titles = append(titles, group.Title)
				all += len(g.Members[group.ID])
			}
		}
		if !reflect.DeepEqual(titles, c.want) || all != len(c.choices) {
			t.Fatalf("%s: groups = %v over %d tools", c.name, titles, all)
		}
		for id, want := range c.members {
			if !reflect.DeepEqual(g.Members[id], want) {
				t.Fatalf("%s: members of %s = %v", c.name, id, g.Members[id])
			}
		}
	}
	one := config.ProviderMetadata{ID: "todoist", Tools: tools("todoist.task.get", "todoist.task.add")}
	if g := config.GroupTools(one, []string{"todoist.task.get", "todoist.task.add"}, ""); g != nil {
		t.Fatalf("a single resource must stay flat, got %v", g.Groups)
	}
}
