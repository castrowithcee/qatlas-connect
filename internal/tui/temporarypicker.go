package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The picker of the temporary row lists every tool with its limited time. Enter opens the durations of the
// marked tool over it, which change the entry that offers the tool; the row takes the changes over only when they
// are kept.

// The help screen IDs of the picker and of the durations over it.
const (
	helpChooseTemporary = "choose/temporary"
	helpChooseDuration  = "choose/duration"
)

// limitRefresh is how old the time that is left may get in the open picker.
const limitRefresh = 10 * time.Second

// durationModal is the list of durations, told apart from the picker it stands over by its type.
type durationModal struct{ listModal }

// temporaryListSpec is the list of the picker: like the tool picker, without ticks.
func temporaryListSpec() kittui.ListSpec {
	return kittui.ListSpec{Columns: toolColumns(true), Keys: listKeys(""), Search: kittui.SearchAsTyped, Wrap: true,
		Empty: tPickNoValue, NoGroup: tToolGroupNotRegistered, Title: listTitle, CloseOutside: true,
		Buttons: []kittui.FormButton{{Action: actEnter, Label: hintLabelID("{enter} choose"), Primary: true},
			{Action: actSave, Label: hintLabelID("{save} keep")}, {Action: actBack, Label: hintLabelID("{back} cancel")}}}
}

// temporaryChoices are the tools of the provider, then the running entries that cover none of them.
func (m *Model) temporaryChoices() []string {
	choices := m.toolChoices(m.formProvider(), nil)
	var others []string
	for entry := range m.limitView(nil).Entries {
		if !slices.Contains(choices, entry) {
			others = append(others, entry)
		}
	}
	slices.Sort(others)
	return append(choices, others...)
}

// temporaryShown reports whether a tool of the form runs for a limited time or is to be offered for one.
func (m *Model) temporaryShown() bool {
	row := m.field(temporaryLabel)
	return row != nil && len(m.temporaryTexts(*row)) > 0
}

// pickerLimits is the limited time of the tools of the open picker, nil where it has no column for it, and, in the
// picker of the temporary row, the blocked tools, which the other picker marks by its ticks.
func (m *Model) pickerLimits(p *valuePicker) (*limitView, map[string]bool) {
	if !p.tools.limits {
		return nil, nil
	}
	if p.tools.inRow {
		view := m.limitView(m.pickerEdits)
		return &view, m.blockedTicks(p.choices)
	}
	view := m.limitView(m.field(temporaryLabel).marked())
	return &view, nil
}

// limitInfo is the limited time of tool in the open picker in full, for its explanation.
func (m *Model) limitInfo(tool string) string {
	if m.valuePick == nil || m.valuePick.tools == nil {
		return ""
	}
	view, _ := m.pickerLimits(m.valuePick)
	if view == nil {
		return ""
	}
	out := ""
	for _, entry := range view.Entries[tool] {
		out += "\n\n" + entry.Tool + " " + tr(tLimitLeftUntil, remainingText(endOf(entry), view.now), untilText(entry, view.now))
	}
	return out
}

// refreshLimits brings the time that is left in the open picker up to date while no key does.
func (m *Model) refreshLimits() {
	p := m.valuePick
	if p == nil || p.tools == nil || !p.tools.limits || m.timeNow().Sub(p.tools.drawn) < limitRefresh {
		return
	}
	m.syncToolItems(p)
}

// markLimited marks the first tool with a limited time, whose group may be folded.
func (m *Model) markLimited(p *valuePicker) {
	view := m.limitView(m.pickerEdits)
	for i, tool := range p.choices {
		if view.edits[tool] != "" || len(view.Entries[tool]) > 0 {
			p.list.Select(choiceID(i))
			return
		}
	}
}

// openDurations opens the durations of the marked tool, or says why it takes none.
func (m *Model) openDurations() {
	p := m.valuePick
	tool, ok := p.selected()
	if !ok {
		return
	}
	view := m.limitView(m.pickerEdits)
	if view.Lasting[tool] {
		p.list.SetNote(tr(tLimitLastingNote), true)
		return
	}
	entry, running := view.target(tool)
	choices, shown := limitChoices()
	if running && view.edits[entry] != limitEnds {
		choices, shown = append(choices, limitEnds), append(shown, tr(tLimitChoiceEnd))
	}
	if view.edits[entry] != "" {
		choices, shown = append(choices, ""), append(shown, tr(tLimitChoiceUndo))
	}
	m.openDurationList(entry, choices, shown, func(choice string) { m.changeLimit(entry, choice) })
}

// limitChoices are the durations every list offers and how they are drawn.
func limitChoices() (choices, shown []string) {
	choices = append(manage.LimitSteps(), manage.LimitCustom)
	shown = slices.Clone(choices)
	shown[len(shown)-1] = labelText(customDurationLabel)
	return choices, shown
}

// openDurationList opens choices, drawn as shown, under title and hands the chosen one to take: a duration that
// reads, typed or not, or any other value of choices.
func (m *Model) openDurationList(title string, choices, shown []string, take func(choice string)) {
	items := make([]kittui.ListItem, len(shown))
	for i, text := range shown {
		items[i] = kittui.ListItem{ID: choiceID(i), Cells: []string{text}}
	}
	list, err := newChoice(kittui.ListSpec{Columns: []kittui.Column{{Title: columnID("duration")}}, Search: kittui.SearchNone,
		Wrap: true, Empty: tPickNoValue}, m.logText(title), items, 0, "{enter} choose", "{back} cancel")
	if err != nil {
		m.fail = err.Error()
		return
	}
	m.showModal(&durationModal{listModal{List: list}}, func(act action) tea.Cmd {
		at, ok := chosen(list, len(choices))
		if act != actEnter || !ok {
			m.closeModal()
			return nil
		}
		if choices[at] == manage.LimitCustom {
			m.openCustomDuration(title, take)
			return nil
		}
		m.closeModal()
		take(choices[at])
		return nil
	})
}

// openCustomDuration asks for a typed duration over the durations and hands it to take. One that does not read keeps
// the dialog open with the reason.
func (m *Model) openCustomDuration(subject string, take func(choice string)) {
	d, err := m.dialogOf(ask{title: tLimitCustomTitle, question: subject, consequence: tr(tActiveCustomHint), input: true,
		keep: actEnter, answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} take")},
			{Action: actBack, Label: hintLabelID("{back} cancel")}}})
	if err != nil {
		m.fail = err.Error()
		return
	}
	m.showModal(d, func(act action) tea.Cmd {
		if act != actEnter {
			m.closeModal()
			return nil
		}
		span := strings.ToLower(strings.TrimSpace(d.Value()))
		if _, err := parseCustomDuration(span); err != nil {
			d.SetMessage(&kittui.Message{Kind: kittui.MessageError, Text: tr(tNoteError, err)})
			return nil
		}
		m.closeModal()
		m.closeModal()
		take(span)
		return nil
	})
}

// durationAsked reports whether the durations may stand open: over the picker or the choice of a request.
func (m *Model) durationAsked() bool { return m.valuePick != nil || m.requestChoice != nil }

// changeLimit makes change the change of entry in the open picker, "" for none, unless the core refuses it.
func (m *Model) changeLimit(entry, change string) {
	edits := slices.DeleteFunc(slices.Clone(m.pickerEdits), func(edit string) bool {
		tool, _, _ := strings.Cut(edit, " ")
		return tool == entry
	})
	if change != "" {
		edits = append(edits, entry+" "+change)
	}
	cfg, name := m.temporaryDraft()
	if err := m.applyTemporary(cfg, name, edits); err != nil {
		m.valuePick.list.SetNote(tr(tLimitRefused, m.redactor.Apply(err.Error())), true)
		return
	}
	m.pickerEdits = edits
	m.syncToolItems(m.valuePick)
}
