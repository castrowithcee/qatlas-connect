package tui

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// kitConnectionScreens are the connection and token forms on the kit's Form for the key line and click tests:
// a new connection, a saved one on its effects, and a new token.
func kitConnectionScreens() []struct {
	name  string
	build func(t *testing.T) *Model
} {
	return []struct {
		name  string
		build func(t *testing.T) *Model
	}{
		{"new connection form", func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionConnections)
			pressNew(t, m)
			return m
		}},
		{"connection form on its effects", func(t *testing.T) *Model { return onEffects(t) }},
		{"token form", func(t *testing.T) *Model {
			m := sizedModel(groupModel(t), 140, 40)
			openSectionByName(t, m, sectionTokens)
			m.openForm("")
			return m
		}},
	}
}

// onEffects is the form of the saved connection wiki-docs, which permits read and create, with the focus on
// its effects: default, read and create, the last two ticked.
func onEffects(t *testing.T) *Model {
	t.Helper()
	m := sizedModel(groupModel(t), 140, 40)
	conn := m.cfg.Connections["wiki-docs"]
	conn.Effects = []config.Effect{config.EffectRead, config.EffectCreate}
	m.cfg.Connections["wiki-docs"] = conn
	openConnection(t, m, "wiki-docs")
	focusField(t, m, effectsLabel)
	return m
}

// kitKinds are the kinds of the fields of the kit form by the label of their row.
func kitKinds(t *testing.T, m *Model) map[string]kittui.FieldKind {
	t.Helper()
	spec, ok := m.kitFormSpec()
	if !ok || m.kf == nil {
		t.Fatal("the form does not run on the kit form")
	}
	kinds := map[string]kittui.FieldKind{}
	for _, f := range spec.Fields {
		kinds[string(f.ID)] = f.Kind
	}
	return kinds
}

// A connection form, new, saved, copied or filled from a template, and the token form run on the kit's Form,
// each row as the field kind of its values.
func TestConnectionAndTokenFormsRunOnTheKitForm(t *testing.T) {
	open := map[string]func(t *testing.T, m *Model){
		"new":   func(t *testing.T, m *Model) { openSectionByName(t, m, sectionConnections); pressNew(t, m) },
		"saved": func(t *testing.T, m *Model) { openConnection(t, m, "wiki-docs") },
		"copy": func(t *testing.T, m *Model) {
			openSectionByName(t, m, sectionConnections)
			selectRow(m, "tracker-triage")
			press(t, m, "C")
		},
		"template": func(t *testing.T, m *Model) {
			openSectionByName(t, m, sectionConnections)
			deliver(m, m.openEntry("", "tracker-issues"))
		},
	}
	want := map[string]kittui.FieldKind{
		"name": kittui.FieldText, "service": kittui.FieldChoice, "credential": kittui.FieldChoice,
		stateLabel: kittui.FieldChoice, accessLabel: kittui.FieldChoice, targetsLabel: kittui.FieldList,
		pathsLabel: kittui.FieldList, blockedLabel: kittui.FieldList, providerLabel: kittui.FieldList,
	}
	for name, show := range open {
		m := sizedModel(groupModel(t), 140, 40)
		show(t, m)
		m.render()
		if m.screen != screenForm || m.section != sectionConnections {
			t.Fatalf("%s: screen %v in %v, want the connection form", name, m.screen, m.section)
		}
		kinds := kitKinds(t, m)
		for label, kind := range want {
			if kinds[label] != kind {
				t.Errorf("%s: row %q is %q on the kit form, want %q", name, label, kinds[label], kind)
			}
		}
		if got := kinds[effectsLabel] + kinds[toolListLabel]; got != kittui.FieldMultiple && got != kittui.FieldList {
			t.Errorf("%s: the access rows are %q and %q, want ticks or a tool list", name, kinds[effectsLabel], kinds[toolListLabel])
		}
	}
	m := sizedModel(groupModel(t), 140, 40)
	openSectionByName(t, m, sectionTokens)
	m.openForm("")
	m.render()
	kinds := kitKinds(t, m)
	if kinds["name"] != kittui.FieldText || kinds[vorbilderLabel] != kittui.FieldList || kinds[expiresLabel] != kittui.FieldText {
		t.Errorf("the token form has the kinds %v", kinds)
	}
}

// The effects tick in their row: space ticks the value at the cursor, a ticked effect drops default and
// default drops every other tick, and the cursor stays where it was.
func TestKitFormEffectsTickInTheRow(t *testing.T) {
	m := onEffects(t)
	ticks := func() []kittui.ChoiceID { return m.kf.form.Values()[kittui.FieldID(effectsLabel)].Selected }
	if got := m.fieldValue(effectsLabel); got != "read, create" {
		t.Fatalf("the effects of wiki-docs read %q, want read, create", got)
	}
	press(t, m, firstKey(t, actSpace))
	if got := m.fieldValue(effectsLabel); got != "" || !slices.Equal(ticks(), []kittui.ChoiceID{choiceRef(0)}) {
		t.Fatalf("ticking default leaves the effects %q and the ticks %v, want default alone", got, ticks())
	}
	press(t, m, firstKey(t, actRight), firstKey(t, actSpace))
	if got := m.fieldValue(effectsLabel); got != "read" || !slices.Equal(ticks(), []kittui.ChoiceID{choiceRef(1)}) {
		t.Fatalf("ticking read leaves the effects %q and the ticks %v, want read alone", got, ticks())
	}
	// The cursor stayed on read, so the next value is create.
	press(t, m, firstKey(t, actRight), firstKey(t, actSpace))
	if got := m.fieldValue(effectsLabel); got != "read, create" {
		t.Errorf("the effects read %q, want read, create", got)
	}
	press(t, m, firstKey(t, actLeft), firstKey(t, actSpace), firstKey(t, actRight), firstKey(t, actSpace))
	if got := m.fieldValue(effectsLabel); got != "none" || !m.formDirty() {
		t.Errorf("without a tick the effects read %q (changed %t), want none as a change", got, m.formDirty())
	}
}

// Enter and a click on a list row open its editor: the target and path lists their screens, the tool lists
// their picker. Coming back, the row shows the new summary.
func TestKitFormListRowsOpenTheirEditor(t *testing.T) {
	for _, c := range []struct {
		label string
		open  func(m *Model) bool
	}{
		{targetsLabel, func(m *Model) bool { return m.screen == screenTargets }},
		{pathsLabel, func(m *Model) bool { return m.screen == screenPaths }},
		{toolListLabel, func(m *Model) bool { return m.modalShown() }},
		{blockedLabel, func(m *Model) bool { return m.modalShown() }},
	} {
		for _, click := range []bool{false, true} {
			m := sizedModel(groupModel(t), 140, 40)
			openConnection(t, m, "tracker-issues")
			focusField(t, m, c.label)
			if click {
				clickTarget(t, m, formTarget(t, m, formFieldItem+c.label))
			} else {
				press(t, m, firstKey(t, actEnter))
			}
			if !c.open(m) {
				t.Errorf("%s (click %t): no editor opened, screen %v", c.label, click, m.screen)
			}
		}
	}
	m := sizedModel(groupModel(t), 140, 40)
	openConnection(t, m, "tracker-issues")
	focusField(t, m, targetsLabel)
	m.field(targetsLabel).entries = append(m.field(targetsLabel).entries, "octo/second")
	m.render()
	if got := m.kf.form.Values()[kittui.FieldID(targetsLabel)].Text; got != m.logText(targetsSummary(m.field(targetsLabel).entries, nil)) {
		t.Errorf("the target row reads %q after a change", got)
	}
}

// A change of the access mode or the state builds the rows that depend on it anew on the kit form.
func TestKitFormDependentRowsFollowTheirChoice(t *testing.T) {
	m := sizedModel(groupModel(t), 140, 40)
	openConnection(t, m, "wiki-docs")
	focusField(t, m, accessLabel)
	press(t, m, firstKey(t, actRight))
	m.render()
	kinds := kitKinds(t, m)
	if _, ok := kinds[effectsLabel]; ok || kinds[toolListLabel] != kittui.FieldList {
		t.Errorf("selected tools shows the rows %v, want the tool list without effects", kinds)
	}
	focusField(t, m, stateLabel)
	press(t, m, firstKey(t, actRight))
	m.render()
	if _, ok := kitKinds(t, m)[activeForLabel]; ok || m.fieldValue(stateLabel) != stateDisabled {
		t.Errorf("a disabled connection still shows its active-for row")
	}
}

// setupEffects is the effects step of the guided setup in a terminal width cells wide, which selects by effect
// and still ticks the effects in the value picker. The steps before it are built without a key, which the
// tests with rebound keys could not press. The test provider registers no tool, so its effects are given here.
func setupEffects(t *testing.T, width int) *Model {
	t.Helper()
	m, _, _, _, _ := newStoreModel(t)
	m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	m.wizard = &setup{provider: m.cfg.Providers()[0]}
	for step := stepProvider; step < stepEffects; step++ {
		m.wizard.pages = append(m.wizard.pages, m.setupPage(step))
	}
	m.setupShow(stepEffects)
	selectAccess(t, m, accessEffects)
	m.field(effectsLabel).choices = []string{"default", "read", "create"}
	return m
}
