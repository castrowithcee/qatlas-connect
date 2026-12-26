package tui

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// toolPick is what the picker of the tool list and of the blocked row holds beyond a value picker: the
// provider's tools, the groups by the key of their row and the entries last handed to the list.
type toolPick struct {
	index *toolIndex
	// groups are the tool groups by row key; the group of the tools the provider no longer registers has the
	// key "", so the list puts it last.
	groups map[string]config.ToolGroup
	// rowOf is the row key of the group of each tool.
	rowOf map[string]string
	items []kittui.ListItem
	// notes says that the cells name a block state or a limited time, which follow the ticks.
	notes bool
	// limits says that a column of its own names the limited time of each tool, and inRow that the picker is the
	// one of the temporary row.
	limits, inRow bool
	// drawn is when the entries were last made.
	drawn time.Time
}

// tool is the registered tool of entry id, if any.
func (p *valuePicker) tool(id kittui.ItemID) (config.ToolMetadata, bool) {
	i, ok := p.tools.index.byID[p.choice(id)]
	if !ok {
		return config.ToolMetadata{}, false
	}
	return p.tools.index.metadata.Tools[i], true
}

// openToolPicker opens the tools of the tool list, the blocked or the temporary row over the form, in the
// provider's groups, which start folded, with one tick row per effect. The ticks of the blocked row block; whole
// groups are stored as a prefix when they are kept (config.BlockedEntriesFor). The temporary row has no ticks:
// enter chooses a duration for the marked tool.
func (m *Model) openToolPicker() {
	f := m.fields[m.focus]
	m.blockTicks, m.blockReleased = nil, nil
	choices, marks := f.choices, maps.Clone(f.selected)
	switch f.label {
	case temporaryLabel:
		choices, m.pickerEdits = m.temporaryChoices(), f.marked()
	case blockedLabel:
		// The tools it can block are those the form does not offer now, so they are worked out on opening.
		choices = m.blockCandidates()
		m.pickerShown, marks = choices, m.blockedTicks(choices)
	}
	if marks == nil {
		marks = map[string]bool{}
	}
	m.pickerMarks = marks
	t := m.newToolPick(f)
	spec := toolListSpec(t.limits)
	if t.inRow {
		spec = temporaryListSpec()
	}
	list, err := kittui.NewList(spec, keymap, titled{translator(false), tr(tFormChooseRow, m.shownLabel(f.label))})
	p := &valuePicker{list: list, choices: choices, tools: t}
	if err == nil {
		err = m.fillToolList(p)
	}
	if err == nil && spec.Ticks {
		err = list.SetTickRows(m.effectRows(p))
	}
	if err == nil && spec.Ticks {
		err = list.SetTicked(tickedIDs(choices, marks))
	}
	if err != nil {
		m.pickerMarks, m.fail = nil, err.Error()
		return
	}
	list.Act(actHome)
	if t.inRow {
		m.markLimited(p)
	}
	m.valuePick = p
	m.clearMessages()
	m.showValuePicker()
}

// newToolPick is what the picker of row f holds, without its groups and entries. The form cannot change the
// provider or the configuration while the picker is open, so the metadata is taken once.
func (m *Model) newToolPick(f field) *toolPick {
	t := &toolPick{index: m.newToolIndex(), groups: map[string]config.ToolGroup{}, rowOf: map[string]string{},
		inRow: f.label == temporaryLabel}
	blocked := m.field(blockedLabel)
	t.limits = t.inRow || f.label == toolListLabel && m.temporaryShown()
	t.notes = t.limits || f.label == toolListLabel && blocked != nil && len(blocked.marked()) > 0
	return t
}

// fillToolList hands the list of p its groups, folded, and its entries.
func (m *Model) fillToolList(p *valuePicker) error {
	grouping := config.GroupTools(p.tools.index.metadata, p.choices, tr(tToolGroupNotRegistered))
	groups := m.registerGroups(p.tools, grouping)
	p.tools.items = m.toolItems(p)
	if err := p.list.SetItems(p.tools.items); err != nil {
		return err
	}
	if err := p.list.SetGroups(groups); err != nil {
		return err
	}
	p.list.SetGrouped(grouping != nil)
	if grouping != nil {
		foldToolGroups(p.list, len(groups))
	}
	return nil
}

// toolColumns are the titles and the dimmed IDs of the tools, with limits the limited time between them.
func toolColumns(limits bool) []kittui.Column {
	columns := []kittui.Column{{Title: columnID("tool")}, {Title: columnID("ID"), Dimmed: true, Flex: true, Optional: limits}}
	if limits {
		columns = slices.Insert(columns, 1, kittui.Column{Title: labelID(temporaryLabel)})
	}
	return columns
}

// toolListSpec is the list of the tool picker, with ticks, a row of all and ticking while a filter is typed.
func toolListSpec(limits bool) kittui.ListSpec {
	return kittui.ListSpec{Columns: toolColumns(limits),
		Keys: listKeys(actSpace), Search: kittui.SearchAsTyped, Wrap: true, Empty: tPickNoValue,
		NoGroup: tToolGroupNotRegistered, Title: listTitle, CloseOutside: true, Ticks: true, AllRow: true,
		TickWhileTyping: true, Buttons: []kittui.FormButton{
			// Enter folds a group row and does nothing on the row of all or a tick row, so the save key keeps.
			{Action: actSave, Label: hintLabelID("{save} keep"), Primary: true},
			{Action: actBack, Label: hintLabelID("{back} cancel")}}}
}

// registerGroups records the groups and the row of each tool in t and returns the list's groups.
func (m *Model) registerGroups(t *toolPick, grouping *config.ToolGrouping) []kittui.ListGroup {
	if grouping == nil {
		return nil
	}
	var groups []kittui.ListGroup
	for i, g := range grouping.Groups {
		// Group IDs are the provider's and may hold what a key may not, so the row key is the index.
		key := ""
		if g.ID != config.UnlistedToolGroup {
			key = "g" + strconv.Itoa(i)
			groups = append(groups, kittui.ListGroup{Key: key, Title: m.logText(g.Title)})
		}
		t.groups[key] = g
		for _, tool := range grouping.Members[g.ID] {
			t.rowOf[tool] = key
		}
	}
	return groups
}

// tickedIDs are the entry IDs of the choices that marks holds.
func tickedIDs(choices []string, marks map[string]bool) []kittui.ItemID {
	var ids []kittui.ItemID
	for i, choice := range choices {
		if marks[choice] {
			ids = append(ids, kittui.ItemID(strconv.Itoa(i)))
		}
	}
	return ids
}

// foldToolGroups folds every group, each by the fold action on its row.
func foldToolGroups(list *kittui.List, groups int) {
	list.Act(actHome)
	for range groups + len(config.Effects()) + 2 {
		if _, ok := list.SelectedGroup(); ok {
			list.Act(actLeft)
		}
		list.Act(actDown)
	}
}

// toolItems are the entries of the tool picker: the title of each tool, and dimmed its ID with what toolTextIn
// says beside it.
func (m *Model) toolItems(p *valuePicker) []kittui.ListItem {
	defer func() { m.blockTicks, m.blockReleased = nil, nil }()
	t := p.tools
	t.drawn = m.timeNow()
	limits, blocked := m.pickerLimits(p)
	items := make([]kittui.ListItem, len(p.choices))
	for i, choice := range p.choices {
		id := kittui.ItemID(strconv.Itoa(i))
		title, rest := "", m.toolTextIn(t.index, choice)
		if tool, ok := p.tool(id); ok && tool.Title != "" {
			title, rest = tool.Title, strings.TrimPrefix(rest, tool.Title+"  ")
		}
		cells := []string{m.logText(title), m.logText(rest)}
		if limits != nil {
			// The block state stands beside the limited time, whose column a narrow terminal keeps.
			note := m.blockNote(t.index, choice)
			if blocked[choice] && !limits.Lasting[choice] {
				note = tr(tFormToolBlocked)
			}
			state := strings.Trim(limits.toolText(choice, t.inRow)+", "+strings.TrimSpace(note), ", ")
			cells = []string{cells[0], m.logText(state), m.logText(strings.TrimSuffix(rest, note))}
		}
		items[i] = kittui.ListItem{ID: id, Cells: cells, Group: t.rowOf[choice]}
	}
	return items
}

// effectRows are the tick rows of the tool picker, one per effect in the order of config.Effects. A row ticks
// the tools of its effect but never one that requires a tools list: that one is ticked by its own box only.
func (m *Model) effectRows(p *valuePicker) []kittui.ListTickRow {
	listedOnly := func(it kittui.ListItem) bool {
		tool, ok := p.tool(it.ID)
		return ok && tool.RequiresToolAllowList
	}
	var rows []kittui.ListTickRow
	for _, effect := range config.Effects() {
		rows = append(rows, kittui.ListTickRow{Key: string(effect), Title: string(effect), Exempt: listedOnly,
			Match: func(it kittui.ListItem) bool {
				tool, ok := p.tool(it.ID)
				return ok && tool.Effect == effect
			}})
	}
	return rows
}

// syncToolTicks takes the ticks of the tool picker into m.pickerMarks, and where the cells name a block state,
// hands the list the cells that follow from the ticks. New cells make the list forget the partial selection of
// a box, so only a change of them does.
func (m *Model) syncToolTicks() {
	p := m.valuePick
	if p == nil || p.tools == nil || m.pickerMarks == nil {
		return
	}
	// A note answers the last key alone.
	p.list.SetNote("", false)
	ticked := map[kittui.ItemID]bool{}
	for _, id := range p.list.Ticked() {
		ticked[id] = true
	}
	for i, choice := range p.choices {
		if ticked[kittui.ItemID(strconv.Itoa(i))] {
			m.pickerMarks[choice] = true
		} else {
			delete(m.pickerMarks, choice)
		}
	}
	if !p.tools.notes {
		return
	}
	m.syncToolItems(p)
}

// syncToolItems hands the list its cells where they changed.
func (m *Model) syncToolItems(p *valuePicker) {
	items := m.toolItems(p)
	same := slices.EqualFunc(items, p.tools.items, func(a, b kittui.ListItem) bool { return slices.Equal(a.Cells, b.Cells) })
	if !same && p.list.SetItems(items) == nil {
		p.tools.items = items
	}
}

// toolRowSubject explains the marked row of the tool picker that is no tool: a tick row by its effect, a group
// by the provider's description and the row of all as the form row it ticks for. ok is false on a tool and in
// any other picker.
func (m *Model) toolRowSubject() (infoSubject, bool) {
	p := m.valuePick
	if p == nil || p.tools == nil {
		return infoSubject{}, false
	}
	if _, ok := p.list.Selected(); ok {
		return infoSubject{}, false
	}
	if effect, ok := p.list.SelectedTickRow(); ok {
		return infoSubject{title: effect}.withTerm("term.effect"), true
	}
	key, ok := p.list.SelectedGroup()
	if !ok {
		f := m.fields[m.focus]
		return infoSubject{title: labelText(f.label), long: m.fieldDetail(f)}.withTerm(m.fieldTerm(f)), true
	}
	group := p.tools.groups[key]
	s := infoSubject{title: group.Title}
	for _, g := range p.tools.index.metadata.Groups {
		if g.ID == group.ID {
			s.long = g.Description
		}
	}
	return s, true
}
