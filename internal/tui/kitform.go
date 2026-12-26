package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// A form that runs on the kit's Form keeps its rows in m.fields, which saving, the leave question and the
// problems read as before; the kit form draws them and takes every key, click and wheel notch. Right after
// each, pullKitForm takes its values and focus into the rows. Whatever changes the rows otherwise (a dependent
// row, the provider table, a refused save) reaches the kit form through syncKitForm before it is drawn or
// handed the next event.

// kitForm is the kit form of the open form and what it was last brought in line with.
type kitForm struct {
	form *kittui.Form
	// seen is what the rows held when the kit form last matched them, and focus the row it had then.
	seen string
	// recipient is the line of where the secret goes, which no row holds.
	recipient string
	focus     int
	// problems names the refused save whose problems the kit form shows.
	problems string
}

// The text IDs of a kit form name a row by its label, its hint by its ID, or a section by its name; formTexts
// resolves them.
const (
	kitLabelText   = "kitform.label."
	kitHintText    = "kitform.hint."
	kitSectionText = "kitform.section."
	kitLeadText    = "kitform.lead."
)

// formKeyActions are the actions the kit form reads.
var formKeyActions = kittui.FormKeys{Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, PageUp: actPageUp,
	PageDown: actPageDown, Left: actLeft, Right: actRight, First: actHome, Last: actEnd, Enter: actEnter,
	Toggle: actSpace, Save: actSave, Back: actBack}

// kitFormUsed reports whether a form is open, which runs on the kit's Form.
func (m *Model) kitFormUsed() bool { return m.fields != nil }

// formTexts is the translator of a kit form: it gives the labels, hints and sections of the rows the texts
// the editor makes for them when they are drawn, so a hint follows the row it belongs to.
type formTexts struct{ m *Model }

func (t formTexts) Lookup(id textID, args ...any) string {
	if text, ok := t.text(id); ok {
		return text
	}
	return translator(false).Lookup(id, args...)
}

func (t formTexts) Find(id textID) (string, bool) {
	if text, ok := t.text(id); ok {
		return text, true
	}
	return translator(false).Find(id)
}

func (t formTexts) text(id textID) (string, bool) {
	s := string(id)
	if name, ok := strings.CutPrefix(s, kitLabelText); ok {
		return labelText(name), true
	}
	if name, ok := strings.CutPrefix(s, kitHintText); ok {
		return t.m.kitHint(name), true
	}
	if name, ok := strings.CutPrefix(s, kitSectionText); ok {
		return sectionText(name), true
	}
	if name, ok := strings.CutPrefix(s, kitLeadText); ok {
		return t.m.sectionLead(name), true
	}
	return "", false
}

// kitHint is the hint under the row with the ID when it has the focus, ending in the info mark where the info
// key explains more than it says and the pane does not stand beside the form.
func (m *Model) kitHint(id string) string {
	at := m.kitRow(id)
	if at < 0 {
		return ""
	}
	f := &m.fields[at]
	hint := strings.Join(strings.Fields(m.fieldHint(*f)), " ")
	if f.copyable {
		hint = tr(tFormKitIDHint)
	}
	if f.kind == fieldEnvName && f.value() != "" {
		// The kit form has no place beside the value, so where the variable resolves from leads the hint.
		hint = strings.TrimSuffix(tr(tFormKitEnvSource, m.envSource(f.value()))+"; "+hint, "; ")
	}
	if !f.readOnly && m.kitMoreBehind(*f, hint) && !m.paneShown() && m.infoReachable() {
		hint += infoMark
	}
	return hint
}

// kitMoreBehind reports whether the explanation of f holds more than its hint: a text of its own or a term.
func (m *Model) kitMoreBehind(f field, hint string) bool {
	s := infoSubject{long: m.rowDetail(f)}.withTerm(m.fieldTerm(f))
	long := strings.Join(strings.Fields(s.long), " ")
	return s.term.ID != "" || (long != "" && long != hint)
}

// choiceRef is the ID of the choice at index i of choices: its value, so it stays the same choice where the others
// change. It is quoted, since a value may be empty.
func choiceRef(choices []string, i int) kittui.ChoiceID {
	return kittui.ChoiceID(strconv.Quote(choices[i]))
}

// choiceAt is the index of the choice with the ID, -1 for none.
func choiceAt(choices []string, id kittui.ChoiceID) int {
	value, err := strconv.Unquote(string(id))
	if err != nil {
		return -1
	}
	return slices.Index(choices, value)
}

// kitField is a row as a field of the kit form; false for a kind that has no kit field yet.
func (m *Model) kitField(f field) (kittui.FormField, bool) {
	out := kittui.FormField{ID: kittui.FieldID(f.label), Section: kittui.SectionID(f.section),
		Label: textID(kitLabelText + f.label)}
	if m.fieldHint(f) != "" {
		out.Hint = textID(kitHintText + f.label)
	}
	switch {
	case f.kind == fieldVaultState:
		// The state is read from the vault each time the form is brought in line, so it never goes stale.
		out.Kind, out.Value.Text = kittui.FieldReadOnly, m.logText(m.vaultStateText())
	case f.readOnly:
		out.Kind, out.Value.Text = kittui.FieldReadOnly, f.value()
		if f.kind == fieldChoice {
			out.Value.Text = m.choiceRowText(f.label, f.value())
		}
		if out.Value.Text == "" {
			// A read-only row without a value says why in its place.
			out.Value.Text, out.Hint = m.logText(m.fieldHint(f)), ""
		}
	case f.kind == fieldText || f.kind == fieldEnvName || f.kind == fieldPayloadNew:
		out.Kind, out.Value.Text = kittui.FieldText, f.text
	case f.kind == fieldChoice && len(f.choices) == 0:
		// A choice with nothing to choose, such as a provider without credentials, only says so.
		out.Kind, out.Value.Text = kittui.FieldReadOnly, wordText(wordNone)
	case f.kind == fieldChoice:
		out.Kind, out.Value.Choice = kittui.FieldChoice, choiceRef(f.choices, f.index)
		for i, c := range f.choices {
			out.Choices = append(out.Choices, kittui.Choice{ID: choiceRef(f.choices, i), Text: m.logText(m.choiceRowText(f.label, c))})
		}
	case f.kind == fieldProvider:
		// The provider table stays the editor of the row.
		out.Kind = kittui.FieldList
		if len(f.choices) > 0 {
			out.Value.Text = m.logText(m.providerShown(f.value()))
		}
	default:
		return m.kitCollection(f, out)
	}
	return out, true
}

// kitCollection is a row of several values, or one the editor acts on itself, as a field of the kit form: the
// effects tick their values in the row, a list of tools, targets or paths shows its summary and opens its
// editor, an action row runs its flow and a key row takes a key.
func (m *Model) kitCollection(f field, out kittui.FormField) (kittui.FormField, bool) {
	switch f.kind {
	case fieldMultiChoice:
		out.Kind = kittui.FieldMultiple
		for i, c := range f.choices {
			out.Choices = append(out.Choices, kittui.Choice{ID: choiceRef(f.choices, i), Text: m.logText(valueText(f.label, c))})
			if f.selected[c] {
				out.Value.Selected = append(out.Value.Selected, choiceRef(f.choices, i))
			}
		}
	case fieldToolList, fieldTargets, fieldPaths:
		out.Kind = kittui.FieldList
		// The summary is the row's value as the list shows it; an empty list is left to the kit
		// form, which says none, so an advanced section without entries stays closed.
		if text := m.logText(ansi.Strip(m.listRowSummary(f))); text != wordText(wordNone) {
			out.Value.Text = text
		}
	case fieldCerts:
		out.Kind = kittui.FieldList
		out.Value.Text = m.logText(certsCount(f.pem))
	case fieldSecret:
		// A role of a keyring or vault credential shows where it resolves from; enter opens the masked prompt.
		out.Kind, out.Value.Text = kittui.FieldList, m.secretRowState(f)
	case fieldVaultAction:
		// An action row runs its flow on enter or a click, with every question of that flow first.
		out.Kind, out.Value.Text = kittui.FieldList, tr(tValueRunsThis)
	case fieldKey:
		// The kit form takes the key; captureKey checks it and the row shows what it then holds.
		out.Kind, out.Value.Text = kittui.FieldKey, keyRowValue(f)
	case fieldMasked:
		// The kit form is never handed a typed value: syncKitForm types it in again after a rebuild.
		out.Kind, out.Stored = kittui.FieldMasked, f.stored
	default:
		return out, false
	}
	return out, true
}

// secretRowState is the summary of a role row of a keyring or vault credential: where its secret resolves
// from, never a value.
func (m *Model) secretRowState(f field) string {
	return m.logText(m.roleState(m.editing, f.label, m.credentialType()))
}

// formCreates reports whether the open form makes a new entry, of which nothing is saved yet.
func (m *Model) formCreates() bool {
	return m.wizard != nil || m.editing == "" && !m.section.isPage()
}

// kitFormSpec is the open form as the content of a kit form; false where a row has no kit field yet. Its
// buttons name what the save bar calls otherwise than save and discard.
func (m *Model) kitFormSpec() (kittui.FormSpec, bool) {
	spec := kittui.FormSpec{Keys: formKeyActions, Creates: m.formCreates()}
	switch {
	case m.wizard != nil:
		// A step of the guided setup goes on to the next one and back to the one before.
		back := kittui.TextKeyBack
		if m.wizard.step == m.wizard.first() {
			back = hintLabelID("{back} cancel setup")
		}
		spec.Buttons = []kittui.FormButton{{Action: actSave, Label: tSetupNextButton}, {Action: actBack, Label: back}}
	case m.section == sectionTokens:
		// A token is only ever created: it goes to the vault, never into the configuration.
		spec.Buttons = []kittui.FormButton{{Action: actSave, Label: tFormCreateButton}}
	case m.section.runsOnly():
		// A page of action rows has nothing to save, so it keeps no room for the save bar.
		spec.ButtonsBelow = true
	}
	declared := map[string]bool{}
	for i, f := range m.fields {
		if f.hidden {
			continue
		}
		field, ok := m.kitField(f)
		if !ok {
			return spec, false
		}
		field.ID = m.kitRowID(i)
		if field.Hint != "" {
			field.Hint = textID(kitHintText + string(field.ID))
		}
		spec.Fields = append(spec.Fields, field)
		if f.section == "" || declared[f.section] {
			continue
		}
		declared[f.section] = true
		s := kittui.FormSection{ID: kittui.SectionID(f.section), Title: textID(kitSectionText + f.section),
			Advanced: f.section == secAdvanced}
		if m.sectionLead(f.section) != "" {
			s.Lead = textID(kitLeadText + f.section)
		}
		spec.Sections = append(spec.Sections, s)
	}
	m.addRecipientField(&spec)
	return spec, true
}

// kitFormState is what the rows hold as the kit form shows them, in a form that compares whole. A masked row
// counts only by whether something was typed into it, so no secret enters the comparison.
func (m *Model) kitFormState() string {
	var b strings.Builder
	b.WriteString(string(uiLang) + strconv.Itoa(int(m.keyring)) + "\x03" + m.pristine)
	for _, f := range m.fields {
		input, summary := f.text, ""
		switch f.kind {
		case fieldMasked:
			input = strconv.FormatBool(input != "")
		case fieldSecret:
			summary = m.secretRowState(f)
		case fieldVaultState:
			summary = m.vaultStateText()
		}
		fmt.Fprintf(&b, "\x01%s\x00%d\x00%t\x00%t\x00%s\x00%d\x00%s\x00%s\x00%s\x00%s", f.label, f.kind, f.readOnly, f.hidden,
			input, f.index, strings.Join(f.choices, "\x02"), f.section, f.stateValue(), summary)
	}
	return b.String()
}

// typeMasked types what the rows hold into the masked fields of a kit form built anew, which is never handed
// a secret as a value: the person typed it there before.
func (m *Model) typeMasked(form *kittui.Form) {
	for i, f := range m.fields {
		if f.kind == fieldMasked && !f.hidden && f.text != "" && form.Focus(m.kitRowID(i)) {
			form.Paste(f.text)
		}
	}
}

// syncKitForm brings the kit form in line with the rows: it builds it anew where the rows changed, hands it the
// problems of a new refused save and moves its focus to the focused row.
func (m *Model) syncKitForm() {
	if !m.kitFormUsed() {
		m.kf = nil
		return
	}
	state := m.kitFormState()
	recipient := m.secretGoesTo()
	rebuilt := m.kf == nil || m.kf.seen != state || m.kf.recipient != recipient
	if rebuilt {
		form := m.newKitForm()
		if form == nil {
			m.kf = nil
			return
		}
		m.typeMasked(form)
		m.kf = &kitForm{form: form, seen: state, recipient: recipient, focus: -1}
	}
	kf := m.kf
	// The preview of a settings page shows its rows without a focus, which stays on the tab line.
	kf.form.SetFocused(!m.pagePreview())
	if key := fmt.Sprintf("%p %p", m.problems.rows, m.problems.other); rebuilt || kf.problems != key {
		problems := m.kitProblems()
		kf.form.SetProblems(problems)
		kf.problems = key
		if len(problems) > 0 {
			// The kit form went to the first row with a problem; the focus of the rows decides.
			kf.focus = -1
		}
	}
	if m.focus != kf.focus && m.focus >= 0 && m.focus < len(m.fields) {
		kf.form.Focus(m.kitRowID(m.focus))
		m.focus = m.kitFocus()
		kf.focus = m.focus
	}
}

// kitProblems are the problems of the refused save that still stand under a row. Those without a row stand
// above the form, as on every form.
func (m *Model) kitProblems() []kittui.FormProblem {
	var out []kittui.FormProblem
	for i, f := range m.fields {
		if f.hidden {
			continue
		}
		for _, line := range m.fieldProblems(f) {
			out = append(out, kittui.FormProblem{Field: m.kitRowID(i), Cause: line})
		}
	}
	return out
}

// kitFocus is the index of the row the kit form has the focus on.
func (m *Model) kitFocus() int {
	if at := m.kitRow(string(m.kf.form.Focused())); at >= 0 {
		return at
	}
	return m.focus
}

// kitRowPrefix leads the ID of a row that has only its position.
const kitRowPrefix = "row "

// kitRowID is the ID of row i in the kit form: its label, or its position where the label is no ID of its own.
// The fields of a payload secret are named by a person or a hand-written file, so such a label may equal that
// of an earlier row, be empty or hold a control character.
func (m *Model) kitRowID(i int) kittui.FieldID {
	label := m.fields[i].label
	if label == "" || strings.HasPrefix(label, kitRowPrefix) || strings.ContainsFunc(label, unicode.IsControl) ||
		slices.ContainsFunc(m.fields[:i], func(f field) bool { return !f.hidden && f.label == label }) {
		return kittui.FieldID(kitRowPrefix + strconv.Itoa(i))
	}
	return kittui.FieldID(label)
}

// kitRow is the index of the visible row with the ID in the kit form, -1 for none.
func (m *Model) kitRow(id string) int {
	for i, f := range m.fields {
		if !f.hidden && string(m.kitRowID(i)) == id {
			return i
		}
	}
	return -1
}

// pullKitForm takes the values and the focus of the kit form into the rows, and hands back what that changed
// in them. A choice that changed brings the rows that depend on it in line, as every way of choosing does.
func (m *Model) pullKitForm() tea.Cmd {
	kf := m.kf
	values := kf.form.Values()
	changed, previous := -1, ""
	for i := range m.fields {
		f := &m.fields[i]
		v, ok := values[m.kitRowID(i)]
		switch {
		case !ok || f.readOnly || f.hidden:
		case f.takesText() && f.text != v.Text:
			f.text = v.Text
		case f.kind == fieldChoice:
			if at := choiceAt(f.choices, v.Choice); at >= 0 && at != f.index {
				changed, previous = i, f.value()
				f.index = at
			}
		case f.kind == fieldMultiChoice:
			m.pullTicks(f, v.Selected)
		}
	}
	focus := m.kitFocus()
	moved := focus != kf.focus
	m.focus, kf.focus, kf.seen = focus, focus, m.kitFormState()
	if kf.form.Capturing() {
		// Every key now goes to captureKey, so only the start of a capture is seen here.
		m.keyCaptureStarted()
	}
	if moved {
		// Leaving a row drops the spaces at its edges where they are seen, as the store drops them.
		m.trimFields()
	}
	var cmd tea.Cmd
	if changed >= 0 {
		m.focus = changed
		cmd = m.choiceChanged(previous)
	}
	m.syncKitForm()
	return cmd
}

// pullTicks takes the ticks of the effects into the row by the rules of toggleMark, where ticking default
// drops every other tick and ticking another drops default, and gives the kit form back what that made of them.
func (m *Model) pullTicks(f *field, selected []kittui.ChoiceID) {
	ticked := map[string]bool{}
	for _, id := range selected {
		if at := choiceAt(f.choices, id); at >= 0 {
			ticked[f.choices[at]] = true
		}
	}
	for _, c := range f.choices {
		if ticked[c] != f.selected[c] {
			toggleMark(f.selected, c, true)
			break
		}
	}
	var kept []kittui.ChoiceID
	for i, c := range f.choices {
		if f.selected[c] {
			kept = append(kept, choiceRef(f.choices, i))
		}
	}
	if !slices.Equal(kept, selected) {
		// SetValue keeps the cursor of the row, which a new kit form would put back on its first value.
		_ = m.kf.form.SetValue(kittui.FieldID(f.label), kittui.FormValue{Selected: kept})
	}
}

// formButtonFocused reports whether a button of the kit form has the focus, which explains no row.
func (m *Model) formButtonFocused() bool {
	if m.kf == nil {
		return false
	}
	_, ok := m.kf.form.FocusedButton()
	return ok
}

// takesText reports whether a row of the kind holds typed text.
func (f field) takesText() bool {
	switch f.kind {
	case fieldText, fieldEnvName, fieldMasked, fieldPayloadNew:
		return true
	}
	return false
}

// stateValue is the value of a row for a comparison of the form: a masked row only says whether something
// was typed, which is all a comparison needs, since a masked row never starts with a value.
func (f field) stateValue() string {
	if f.kind == fieldCerts {
		return f.pem
	}
	if f.kind == fieldMasked {
		return strconv.FormatBool(f.text != "")
	}
	if f.derived {
		// Choosing the provider the row already shows is a change to save.
		return f.value() + "\x01derived"
	}
	return f.value()
}
