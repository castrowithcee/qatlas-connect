package tui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The temporary row of a connection form offers single tools until an end of their own. Its entries are the
// changes the person made, each "<entry> <duration>" or "<entry> end", so the row reads as changed exactly
// while it holds one; the entries that run come from the configuration. A duration counts from the save.

const temporaryLabel = "temporary"

// limitEnds is the change that ends a running entry, in place of a duration.
const limitEnds = "end"

// temporaryField is the temporary row, without a change.
func temporaryField() field {
	f := field{label: temporaryLabel, kind: fieldToolList, hint: tr(tLimitHint), detail: tr(tLimitDetail)}
	f.setEntries(nil)
	return f
}

// picksTools reports whether the row opens the tool picker.
func (f field) picksTools() bool {
	return f.kind == fieldToolList && (f.label == toolListLabel || f.label == blockedLabel || f.label == temporaryLabel)
}

// pickedEntries are the entries the open picker would leave on its row, false for a row that keeps its ticks.
func (m *Model) pickedEntries() ([]string, bool) {
	switch m.fields[m.focus].label {
	case blockedLabel:
		return m.blockedFromPicker(), true
	case temporaryLabel:
		return m.pickerEdits, true
	}
	return nil, false
}

// temporaryEdits are the changes of the temporary row as the core takes them.
func temporaryEdits(entries []string) []manage.TemporaryEdit {
	var out []manage.TemporaryEdit
	for _, entry := range entries {
		tool, duration, _ := strings.Cut(entry, " ")
		edit := manage.TemporaryEdit{Tool: tool}
		if duration != limitEnds {
			// The duration was read when it was chosen.
			edit.Span, _ = manage.ParseLimit(duration)
		}
		out = append(out, edit)
	}
	return out
}

// setConnection puts conn on name with the temporary tools the entry has and the changes of the temporary row,
// whose durations start now. Entries of another provider name no tool of the new one and go.
func (m *Model) setConnection(cfg *config.Config, name string, conn config.Connection) error {
	was := cfg.Connections[name]
	if cfg.Services[was.Service].Provider == cfg.Services[conn.Service].Provider {
		conn.TemporaryTools = was.TemporaryTools
	}
	if err := cfg.SetConnection(name, conn); err != nil {
		return err
	}
	row := m.field(temporaryLabel)
	if row == nil {
		return nil
	}
	return m.applyTemporary(cfg, name, row.marked())
}

func (m *Model) applyTemporary(cfg *config.Config, name string, entries []string) error {
	now := m.timeNow()
	return manage.EditTemporaryTools(cfg, name, now, manage.SettleTemporaryEdits(cfg, name, now, temporaryEdits(entries))...)
}

// temporaryDraft is a copy of the configuration that holds the connection as the form selects and bounds its tools
// now, with the temporary tools as saved, and its name there. While the tool list is open its ticks count.
func (m *Model) temporaryDraft() (*config.Config, string) {
	cfg, name := m.cfg.Clone(), m.editing
	if name == "" {
		name = temporaryLabel
		delete(cfg.Connections, name)
	}
	conn := config.Connection{Service: m.fieldValue("service")}
	conn.Tools, conn.Effects = m.formSelection()
	if m.valuePick != nil && m.fields[m.focus].label == toolListLabel {
		conn.Tools = m.tickedNow()
	}
	if cfg.Services[cfg.Connections[name].Service].Provider == cfg.Services[conn.Service].Provider {
		conn.TemporaryTools = cfg.Connections[name].TemporaryTools
	}
	_, conn.Files, _ = m.connectionLists()
	if row := targetRowOf(m.fields); row != nil {
		conn.Target, conn.Targets = manage.SplitTargets(row.reachable())
		conn.Exclude = excludesOf(row.entries, row.excluded)
	}
	_ = cfg.SetConnection(name, conn)
	return cfg, name
}

// limitView words the limited time of the tools of the form.
type limitView struct {
	manage.TemporaryView
	now time.Time
	// running are the entries that run, and edits the change of an entry: a duration or limitEnds.
	running []config.TemporaryTool
	edits   map[string]string
	// saved are the changes a save makes, which also end what the selection offers without an end.
	saved []manage.TemporaryEdit
}

func (m *Model) limitView(entries []string) limitView {
	cfg, name := m.temporaryDraft()
	now := m.timeNow()
	view := limitView{TemporaryView: manage.TemporaryViewOf(cfg, name, now), now: now, edits: map[string]string{},
		running: cfg.Connections[name].WithoutExpiredTools(now).TemporaryTools,
		saved:   manage.SettleTemporaryEdits(cfg, name, now, temporaryEdits(entries))}
	for _, entry := range entries {
		tool, change, _ := strings.Cut(entry, " ")
		view.edits[tool] = change
	}
	return view
}

// change is the change of entry as a save makes it: a duration, limitEnds, or "" for none.
func (v limitView) change(entry string) string {
	i := slices.IndexFunc(v.saved, func(edit manage.TemporaryEdit) bool { return edit.Tool == entry })
	switch {
	case i < 0:
		return ""
	case v.saved[i].Span > 0:
		return v.edits[entry]
	}
	return limitEnds
}

// entryText is what a save makes of one running entry, or stays where it changes nothing.
func (v limitView) entryText(entry config.TemporaryTool, stays string) string {
	switch change := v.change(entry.Tool); {
	case change == limitEnds && v.edits[entry.Tool] != limitEnds:
		return tr(tLimitSettles)
	case change == limitEnds:
		return tr(tLimitEnds)
	case change != "":
		return tr(tLimitPending, change)
	}
	return stays
}

// target is the entry a change of tool is made to: the one that offers it, else its own. running says it runs.
func (v limitView) target(tool string) (entry string, running bool) {
	if entries := v.Entries[tool]; len(entries) > 0 {
		return entries[0].Tool, true
	}
	return tool, false
}

// toolText is the limited time of tool: what is left, what a save changes, and the entry that offers it where that
// is not its own. A tool offered without an end says so in the picker of the row alone, where ticks show nothing.
func (v limitView) toolText(tool string, inRow bool) string {
	if v.Lasting[tool] {
		own := slices.ContainsFunc(v.Entries[tool], func(e config.TemporaryTool) bool { return e.Tool == tool })
		switch {
		case own || v.edits[tool] != "":
			return tr(tLimitSettles)
		case inRow:
			return tr(tLimitLasting)
		}
		return ""
	}
	if len(v.Entries[tool]) == 0 {
		if change := v.change(tool); change != "" {
			return tr(tLimitPending, change)
		}
		return ""
	}
	var parts []string
	for _, entry := range v.Entries[tool] {
		part := v.entryText(entry, tr(tActiveLeft, remainingText(endOf(entry), v.now)))
		if entry.Tool != tool {
			part = tr(tLimitBy, part, entry.Tool)
		}
		parts = append(parts, part)
		if v.change(entry.Tool) != limitEnds {
			break
		}
	}
	return strings.Join(parts, ", ")
}

// rowTexts are the entries of the row: those that run, then the tools newly offered. The row is not drawn anew as
// time passes, so it names the end and not what is left.
func (v limitView) rowTexts() []string {
	var out []string
	known := map[string]bool{}
	for _, entry := range v.running {
		known[entry.Tool] = true
		out = append(out, entry.Tool+" "+v.entryText(entry, tr(tLimitUntil, untilText(entry, v.now))))
	}
	var added []string
	for tool, change := range v.edits {
		switch {
		case known[tool] || change == limitEnds:
		case v.Lasting[tool]:
			added = append(added, tool+" "+tr(tLimitSettles))
		default:
			added = append(added, tool+" "+tr(tLimitPending, change))
		}
	}
	slices.Sort(added)
	return append(out, added...)
}

func (m *Model) temporaryTexts(f field) []string {
	if len(m.cfg.Connections[m.editing].TemporaryTools) == 0 && len(f.marked()) == 0 {
		return nil
	}
	return m.limitView(f.marked()).rowTexts()
}

// temporarySummary is the value of the temporary row.
func (m *Model) temporarySummary(f field) string {
	if texts := m.temporaryTexts(f); len(texts) > 0 {
		return strings.Join(texts, ", ")
	}
	return emptyValue(wordNone)
}

// temporaryDetail is the explanation of the temporary row, which names its entries in full.
func (m *Model) temporaryDetail(f field) string {
	return strings.Join(append([]string{f.detail}, m.temporaryTexts(f)...), "\n\n")
}

// untilText is the end of a running entry as a local time, with the date only when it is not today.
func untilText(entry config.TemporaryTool, now time.Time) string {
	return unlockDeadlineText(endOf(entry), now)
}

// runningTemporary are the temporary entries of conn that run now, the one that ends first leading.
func (m *Model) runningTemporary(conn config.Connection) []config.TemporaryTool {
	entries := conn.WithoutExpiredTools(m.timeNow()).TemporaryTools
	slices.SortStableFunc(entries, func(a, b config.TemporaryTool) int {
		return cmp.Or(endOf(a).Compare(endOf(b)), cmp.Compare(a.Tool, b.Tool))
	})
	return entries
}

func endOf(entry config.TemporaryTool) time.Time {
	at, _ := config.ParseExpiryTime(entry.Until)
	return at
}

// temporaryFacts are the temporary tools of conn that run, for the detail pane: each with its time on a line of its
// own, which a narrow pane keeps whole.
func (m *Model) temporaryFacts(conn config.Connection) []detailFact {
	now, provider := m.timeNow(), m.cfg.Services[conn.Service].Provider
	var texts []string
	for _, entry := range m.runningTemporary(conn) {
		texts = append(texts, m.toolEntryLabel(provider, entry.Tool),
			tr(tLimitLeftUntil, remainingText(endOf(entry), now), untilText(entry, now)))
	}
	return listFacts("Temporary", texts, 16)
}

// withTemporaryCount adds the temporary tools that run to state, the state of conn in the list: how many, and the
// time that is left, from the first end to the last. A connection that is off offers none.
func (m *Model) withTemporaryCount(state string, conn config.Connection) string {
	entries := m.runningTemporary(conn)
	if len(entries) == 0 || !strings.HasPrefix(state, stateActive) {
		return state
	}
	now := m.timeNow()
	left := remainingText(endOf(entries[0]), now)
	if last := remainingText(endOf(entries[len(entries)-1]), now); last != left {
		left = tr(tLimitRange, left, last)
	}
	left = tr(tActiveLeft, left)
	count := m.toolsSelectedCount(m.cfg.Services[conn.Service].Provider, conn.RunningTools(now))
	if count == 1 {
		return state + " · " + tr(tLimitOneTool, left)
	}
	return state + " · " + tr(tLimitTools, count, left)
}
