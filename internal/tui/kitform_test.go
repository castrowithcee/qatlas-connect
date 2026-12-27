package tui

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The items of the kit form's targets start with a control character and the kind of the target.
const (
	formFieldItem   = "\x00F"
	formTickItem    = "\x00T"
	formOptionItem  = "\x00O"
	scrollBarItem   = "\x00scroll"
	formPanelItem   = "\x00L"
	barPanelItem    = "\x00p"
	formSectionItem = "\x00S"
	formButtonItem  = "\x00B"
)

// kitServiceForm opens a new service form in a terminal of w by h cells.
func kitServiceForm(t *testing.T, w, h int) *Model {
	t.Helper()
	m := sizedModel(groupModel(t), w, h)
	openSectionByName(t, m, sectionServices)
	pressNew(t, m)
	if m.kf == nil {
		t.Fatal("the service form does not run on the kit form")
	}
	return m
}

// withChoiceRow adds a choice row to the open service form and puts its rows in two sections, so the bridge
// shows a choice and sections, which the service form has none of yet. The form counts as unchanged.
func withChoiceRow(t *testing.T, m *Model, detail string) *Model {
	t.Helper()
	for i := range m.fields {
		m.fields[i].section = secGeneral
		if m.fields[i].label == "base url" || m.fields[i].label == certsLabel || m.fields[i].label == providerNoteLabel {
			m.fields[i].section = secService
		}
	}
	mode := choiceField("mode", []string{"read", "write", "admin"}, "read").
		withHint("how far the service may reach on behalf of the connections that use it").withDetail(detail)
	m.fields = append(m.fields, mode.inSection(secService))
	m.keepPristine()
	m.render()
	if m.kf == nil {
		t.Fatal("the form with a choice row does not run on the kit form")
	}
	return m
}

// kitFormScreens are the forms on the kit's Form for the key line and click tests: the service form on a row
// and on its save button, and with a choice row and sections beside the pane, without it, and with the list of
// values open.
func kitFormScreens() []struct {
	name  string
	build func(t *testing.T) *Model
} {
	choice := func(w, h int, keys ...string) func(t *testing.T) *Model {
		return func(t *testing.T) *Model {
			m := withChoiceRow(t, kitServiceForm(t, w, h), "the long explanation of the mode")
			focusField(t, m, "mode")
			press(t, m, keys...)
			return m
		}
	}
	screens := []struct {
		name  string
		build func(t *testing.T) *Model
	}{
		{"service form", func(t *testing.T) *Model { return kitServiceForm(t, 140, 40) }},
		{"service form on its save button", func(t *testing.T) *Model {
			m := kitServiceForm(t, 140, 40)
			press(t, m, "shift+tab")
			return m
		}},
		{"form with sections beside the pane", choice(140, 40)},
		{"form with sections and the info mark", choice(100, 40)},
		{"form with the list of values open", choice(100, 40, "enter")},
	}
	return append(append(append(screens, kitConnectionScreens()...), kitCredentialScreens()...), kitSettingsScreens()...)
}

// formTarget is the target of the kit form whose item is item.
func formTarget(t *testing.T, m *Model, item string) kittui.Target {
	t.Helper()
	m.render()
	for _, target := range m.listTargets {
		if target.Zone == kittui.ZoneForm && target.Item == item {
			return target
		}
	}
	t.Fatalf("the kit form drew no target %q", item)
	return kittui.Target{}
}

// formButton is the target of the button of the kit form, or of its save bar, that stands for act.
func formButton(t *testing.T, m *Model, act action) kittui.Target {
	t.Helper()
	m.render()
	for _, target := range m.listTargets {
		if target.Action == act && strings.HasPrefix(target.Item, formButtonItem) {
			return target
		}
	}
	t.Fatalf("the kit form has no button for %q:\n%s", act, ansi.Strip(m.render()))
	return kittui.Target{}
}

// withoutScrollBars are the targets that stand for a key; a scroll bar is dragged.
func withoutScrollBars(targets []kittui.Target) []kittui.Target {
	return slices.DeleteFunc(slices.Clone(targets), func(t kittui.Target) bool { return t.Item == scrollBarItem })
}

// uncovered are the targets whose middle the open list or calendar of a kit form leaves in sight, without the free
// cells of that list; its own targets stand all.
func uncovered(targets []kittui.Target) []kittui.Target {
	panel := slices.IndexFunc(targets, func(t kittui.Target) bool { return t.Item == formPanelItem })
	if panel < 0 {
		return targets
	}
	r, out := targets[panel].Rect, slices.Clone(targets[panel+1:])
	for _, t := range targets[:panel] {
		x, y := t.Rect.X+(t.Rect.Width-1)/2, t.Rect.Y+(t.Rect.Height-1)/2
		if x < r.X || x >= r.X+r.Width || y < r.Y || y >= r.Y+r.Height {
			out = append(out, t)
		}
	}
	return out
}

// clickTarget clicks the middle of a target.
func clickTarget(t *testing.T, m *Model, target kittui.Target) {
	t.Helper()
	clickAt(t, m, target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y+(target.Rect.Height-1)/2)
}

// tabsTo are the tab presses from the focus of the kit form to the row label: tab stops on the rows that take
// input and then on the save and the back button of the save bar, where it stands.
func tabsTo(t *testing.T, m *Model, label string) []string {
	t.Helper()
	var stops []string
	for i, f := range m.fields {
		if !f.hidden && !f.readOnly && !m.skipped(i) && (f.kind != fieldChoice || len(f.choices) > 0) {
			stops = append(stops, f.label)
		}
	}
	n := len(stops)
	for _, target := range m.listTargets {
		if strings.HasPrefix(target.Item, formButtonItem) {
			n++
		}
	}
	at := slices.Index(stops, m.fields[m.focus].label)
	if act, ok := m.kf.form.FocusedButton(); ok {
		at = len(stops)
		if act == actSave {
			at++
		}
	}
	return slices.Repeat([]string{firstKey(t, actNext)}, ((slices.Index(stops, label)-at)%n+n)%n)
}

// rowTargetKeys are the keys that do what a click on the row label of the kit form does.
func rowTargetKeys(t *testing.T, m *Model, label string) []string {
	t.Helper()
	keys := tabsTo(t, m, label)
	switch m.visibleField(label).kind {
	case fieldChoice, fieldProvider, fieldToolList, fieldTargets, fieldPaths, fieldSecret, fieldVaultAction, fieldCerts:
		keys = append(keys, firstKey(t, actEnter))
	}
	return keys
}

// formTargetKeys are the keys that do what a click on the target of the kit form does.
func formTargetKeys(t *testing.T, m *Model, target kittui.Target) []string {
	t.Helper()
	item := target.Item
	switch {
	case m.valuesOpen() && !strings.HasPrefix(item, formOptionItem):
		// Beside the open list a click only closes it.
		return []string{firstKey(t, actBack)}
	case strings.HasPrefix(item, formButtonItem):
		return []string{firstKey(t, target.Action)}
	case strings.HasPrefix(item, formOptionItem):
		id, choice, _ := strings.Cut(strings.TrimPrefix(item, formOptionItem), "\x00")
		at := choiceAt(m.visibleField(id).choices, kittui.ChoiceID(choice))
		from := m.visibleField(id).index
		keys := slices.Repeat([]string{firstKey(t, actDown)}, max(at-from, 0))
		keys = append(keys, slices.Repeat([]string{firstKey(t, actUp)}, max(from-at, 0))...)
		return append(keys, firstKey(t, actEnter))
	case strings.HasPrefix(item, formSectionItem):
		// A section is entered on its first row.
		section := strings.TrimPrefix(item, formSectionItem)
		if m.sectionClosed(section) {
			// Tab steps over a closed section, so it is entered by jumping there.
			at := func(name string) int {
				return slices.IndexFunc(m.formSections(), func(e sectionEntry) bool { return e.name == name })
			}
			return slices.Repeat([]string{firstKey(t, actPageDown)}, at(section)-at(m.currentSection()))
		}
		for _, f := range m.fields {
			if f.section == section && !f.readOnly && !f.hidden {
				return tabsTo(t, m, f.label)
			}
		}
	case strings.HasPrefix(item, formFieldItem):
		return rowTargetKeys(t, m, strings.TrimPrefix(item, formFieldItem))
	case strings.HasPrefix(item, formTickItem):
		// A tick box is ticked on its row with the cursor moved from the first value, where a new form has it.
		id, choice, _ := strings.Cut(strings.TrimPrefix(item, formTickItem), "\x00")
		at := choiceAt(m.visibleField(id).choices, kittui.ChoiceID(choice))
		keys := append(tabsTo(t, m, id), slices.Repeat([]string{firstKey(t, actRight)}, at)...)
		return append(keys, firstKey(t, actSpace))
	}
	t.Fatalf("the form target %q is of no known kind", item)
	return nil
}

// assertFormTargetsClickAsKeys requires every target of the kit form to act as its keys: a row, a value of
// the open list, a section, a button and the info mark; a notch of the wheel over the form acts as down.
func assertFormTargetsClickAsKeys(t *testing.T, base *Model, build func(t *testing.T) *Model, wheels *wheelNotches) {
	t.Helper()
	if base.kf == nil || base.screen != screenForm || base.modalShown() {
		return
	}
	for _, target := range uncovered(base.listTargets) {
		if target.Zone == kittui.ZoneDetail {
			// A notch over the explanation pane scrolls it and leaves the form as it is.
			wheels.add("kit form pane", build, target.Rect.X+target.Rect.Width/2, target.Rect.Y+target.Rect.Height/2)
		}
		if target.Zone != kittui.ZoneForm || target.Item == scrollBarItem {
			continue
		}
		x, y := target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y+(target.Rect.Height-1)/2
		if target.Item == "" {
			wheels.add("kit form", build, x, y, firstKey(t, actDown))
			continue
		}
		if strings.HasPrefix(target.Item, formFieldItem) {
			// A tick box of the row may stand in its middle.
			x = target.Rect.X
		}
		assertClickActsAsKey(t, build, x, y, formTargetKeys(t, base, target)...)
	}
	if x, y, ok := infoMarkCell(base); ok {
		key := firstKey(t, actInfo)
		if base.valuesOpen() {
			key = firstKey(t, actBack)
		}
		assertClickActsAsKey(t, build, x, y, key)
	}
}

// infoMarkCell is the middle cell of the first info mark in the frame drawn last.
func infoMarkCell(m *Model) (x, y int, ok bool) {
	for row, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if at := strings.Index(line, infoMark); at >= 0 {
			return ansi.StringWidth(line[:at]) + 2, row, true
		}
	}
	return 0, 0, false
}

// The kit form screens draw every kind of target the click test covers.
func TestKitFormScreensDrawEveryKindOfTarget(t *testing.T) {
	seen := map[string]bool{}
	for _, screen := range kitFormScreens() {
		m := screen.build(t)
		m.render()
		for _, target := range m.listTargets {
			if target.Zone == kittui.ZoneForm && len(target.Item) >= 2 {
				seen[target.Item[:2]] = true
			}
		}
		if _, _, ok := infoMarkCell(m); ok {
			seen["info"] = true
		}
	}
	for _, kind := range []string{formFieldItem, formTickItem, formOptionItem, formSectionItem, formButtonItem, "info"} {
		if !seen[kind] {
			t.Errorf("no kit form screen drew a target of kind %q", kind)
		}
	}
}

// The service form shows the focus as a marker before the label and the value in its frame, and its buttons
// save and back below the rows.
func TestTheServiceFormDrawsItsRowsAndButtons(t *testing.T) {
	m := kitServiceForm(t, 140, 40)
	plain := ansi.Strip(m.render())
	for _, want := range []string{"> " + labelText("name"), "╭", " save ", " discard "} {
		if !strings.Contains(plain, want) {
			t.Errorf("the service form lacks %q:\n%s", want, plain)
		}
	}
	if m.View().Cursor != nil {
		t.Error("the kit form sets the terminal cursor; it draws its own")
	}
}

// Tab and shift+tab cycle through the rows and the buttons, up and down stop at the ends, and enter on the
// last row does nothing.
func TestKitFormKeysCycleWithTabAndStopWithTheArrows(t *testing.T) {
	m := kitServiceForm(t, 140, 40)
	press(t, m, "up")
	if label := m.fields[m.focus].label; label != "name" || m.formButtonFocused() {
		t.Fatalf("up on the first row moved to %q", label)
	}
	press(t, m, "tab", "tab", "tab", "tab", "tab")
	if act, ok := m.kf.form.FocusedButton(); !ok || act != actBack {
		t.Fatalf("five tabs from the name: button %q %v, want the discard button, which stands first", act, ok)
	}
	press(t, m, "tab")
	if act, ok := m.kf.form.FocusedButton(); !ok || act != actSave {
		t.Fatalf("six tabs from the name: button %q %v, want the save button", act, ok)
	}
	press(t, m, "tab")
	if m.fields[m.focus].label != "name" || m.formButtonFocused() {
		t.Fatalf("tab from the last button reached %q, want the first row", m.fields[m.focus].label)
	}
	press(t, m, "shift+tab")
	if act, ok := m.kf.form.FocusedButton(); !ok || act != actSave {
		t.Fatalf("shift+tab from the first row: button %q %v, want the save button", act, ok)
	}
	focusField(t, m, providerNoteLabel)
	press(t, m, "down", "enter")
	if m.fields[m.focus].label != providerNoteLabel || m.formButtonFocused() || m.screen != screenForm {
		t.Errorf("down and enter on the last row moved to %q, screen %v", m.fields[m.focus].label, m.screen)
	}
}

// A choice row opens its values below itself with enter or a click, left, right and / do nothing. A second
// click closes the list, a click on a value takes it.
func TestKitFormChoiceRowOpensItsValuesBelowIt(t *testing.T) {
	m := withChoiceRow(t, kitServiceForm(t, 100, 40), "")
	focusField(t, m, "mode")
	press(t, m, "/")
	if m.kf.form.Open() || m.screen != screenForm {
		t.Fatalf("/ opened the values or left the form: screen %v", m.screen)
	}
	press(t, m, "right", "right", "left")
	if got := m.fieldValue("mode"); got != "read" || m.kf.form.Changed() {
		t.Errorf("left and right changed the value to %q", got)
	}
	press(t, m, "enter")
	if !m.kf.form.Open() || !strings.Contains(ansi.Strip(m.render()), "read") {
		t.Fatal("enter did not open the values below the row")
	}
	press(t, m, "esc")
	if m.kf.form.Open() || m.screen != screenForm {
		t.Fatalf("esc did not close the values alone: screen %v", m.screen)
	}
	clickTarget(t, m, formTarget(t, m, formFieldItem+"mode"))
	if !m.kf.form.Open() {
		t.Fatal("a click on the choice row did not open its values")
	}
	clickTarget(t, m, formTarget(t, m, formFieldItem+"mode"))
	if m.kf.form.Open() {
		t.Fatal("a second click on the row did not close its values")
	}
	clickTarget(t, m, formTarget(t, m, formFieldItem+"mode"))
	clickTarget(t, m, formTarget(t, m, formOptionItem+"mode\x00"+strconv.Quote("write")))
	if got := m.fieldValue("mode"); got != "write" || m.kf.form.Open() {
		t.Errorf("a click on a value: mode %q, open %v, want write taken", got, m.kf.form.Open())
	}
}

// A click on the provider row opens the provider table, as enter does.
func TestKitFormProviderRowClicksAsEnter(t *testing.T) {
	m := kitServiceForm(t, 140, 40)
	clickTarget(t, m, formTarget(t, m, formFieldItem+providerLabel))
	if m.screen != screenProviders {
		t.Fatalf("a click on the provider row = screen %v, want the provider table", m.screen)
	}
}

// The buttons act as their keys: back leaves an unchanged form and asks on a changed one, save saves.
func TestKitFormButtonsSaveAndLeave(t *testing.T) {
	m := kitServiceForm(t, 140, 40)
	clickTarget(t, m, formButton(t, m, actBack))
	if m.screen == screenForm {
		t.Fatal("back on an unchanged form stayed on the form")
	}
	m, path := pasteServiceForm(t)
	sizedModel(m, 140, 40)
	clickTarget(t, m, formButton(t, m, actBack))
	if m.screen != screenLeave {
		t.Fatalf("back on a changed form = screen %v, want the leave question", m.screen)
	}
	press(t, m, "esc")
	clickTarget(t, m, formButton(t, m, actSave))
	if m.fail != "" || !strings.HasPrefix(m.said(), "Saved") {
		t.Fatalf("save: fail %q status %q", m.fail, m.said())
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("save wrote no configuration: %v", err)
	}
}

// The hint under the focused row wraps instead of being cut, and ends in the info mark only where the
// explanation holds more and the pane is not beside the form; a click on the mark opens the explanation.
func TestKitFormHintWrapsAndMarksOnlyAMoreBehindIt(t *testing.T) {
	m := withChoiceRow(t, kitServiceForm(t, 60, 30), "the long explanation of the mode")
	focusField(t, m, "mode")
	plain := strings.Join(strings.Fields(unbarred(ansi.Strip(m.render()))), " ")
	if !strings.Contains(plain, "how far the service may reach on behalf of the connections that use it (i)") {
		t.Errorf("the hint is cut or lacks the mark:\n%s", ansi.Strip(m.render()))
	}
	x, y, ok := infoMarkCell(m)
	if !ok {
		t.Fatal("no info mark drawn")
	}
	clickAt(t, m, x, y)
	if m.explanation() == nil {
		t.Fatal("a click on the info mark did not open the explanation")
	}
	for name, build := range map[string]func() *Model{
		"pane":         func() *Model { return withChoiceRow(t, kitServiceForm(t, 140, 40), "the long explanation") },
		"hint is all":  func() *Model { return withChoiceRow(t, kitServiceForm(t, 60, 30), "") },
		"text is read": func() *Model { return kitServiceForm(t, 60, 30) },
	} {
		m := build()
		if name != "text is read" {
			focusField(t, m, "mode")
		}
		if _, _, ok := infoMarkCell(m); ok {
			t.Errorf("%s: the info mark is drawn", name)
		}
	}
}

// The pane beside the form scrolls with the wheel over it, the focus stays, and a row without an explanation
// leaves the pane empty with its width unchanged.
func TestKitFormPaneScrollsWithTheWheelAndStaysEmptyWithoutText(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("the explanation of the mode runs over several lines. ", 14))
	m := withChoiceRow(t, kitServiceForm(t, 140, 24), long)
	focusField(t, m, "mode")
	if !m.paneShown() {
		t.Fatal("no pane at 140 columns")
	}
	before, focus := m.render(), m.focus
	var pane kittui.Target
	for _, target := range m.listTargets {
		if target.Zone == kittui.ZoneDetail {
			pane = target
		}
	}
	if pane.Rect.Width == 0 {
		t.Fatal("the pane drew no target")
	}
	wheelAt(t, m, pane.Rect.X+pane.Rect.Width/2, pane.Rect.Y+pane.Rect.Height/2, tea.MouseWheelDown)
	if m.focus != focus || m.render() == before {
		t.Errorf("the wheel over the pane moved the focus (%d, was %d) or did not scroll it", m.focus, focus)
	}
	// A focused button has no explanation: the pane stays empty and as wide as before.
	press(t, m, "tab")
	plain := ansi.Strip(m.render())
	if strings.Contains(plain, "no further explanation") {
		t.Errorf("an empty explanation shows text:\n%s", plain)
	}
	if !strings.Contains(plain, tr(tFormHelpTitle)) {
		t.Errorf("the pane frame is missing for a row without an explanation:\n%s", plain)
	}
}

// The info mark stands exactly where the pane does not, and a click on it opens the explanation as the key does.
func TestKitFormInfoMarkAndPaneExcludeEachOther(t *testing.T) {
	for _, width := range []int{119, 120} {
		m := withChoiceRow(t, kitServiceForm(t, width, 30), "the long explanation of the mode")
		focusField(t, m, "mode")
		_, _, mark := infoMarkCell(m)
		if mark == m.paneShown() {
			t.Errorf("width %d: mark %t, pane %t", width, mark, m.paneShown())
		}
	}
}
