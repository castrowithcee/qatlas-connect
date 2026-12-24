// The choice after accepting a request to offer tools: without an end or for a limited time. What each way does is
// what the core's preview says.
package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// acceptRequest opens the choice of how to accept the ticked tools, with the way that has no end marked, so
// accepting for good is one more key. Nothing to accept any more is settled at once.
func (m *Model) acceptRequest(r manage.OpenRequest) tea.Cmd {
	if creates(r) {
		return m.acceptCreate(r)
	}
	sel, ok := m.selectionOf(r)
	if !ok {
		return nil
	}
	preview, err := m.svc.PreviewRequestDecision(sel)
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		m.refreshRequests()
		return nil
	}
	if removes(r) {
		m.openRemoveChoice(sel, preview)
		return nil
	}
	if len(preview.Entries) == 0 {
		return m.decideRequest(manage.RequestDecision{RequestSelection: sel, Action: manage.RequestAccept})
	}
	c := &requestChoice{selection: sel, preview: preview}
	switch {
	case !preview.ByEffects:
		c.modes = []manage.AcceptMode{"", manage.AcceptTemporary}
	case len(preview.AddEffectsBlockedBy) > 0:
		c.modes = []manage.AcceptMode{manage.AcceptSwitchToList, manage.AcceptTemporary}
	default:
		c.modes = []manage.AcceptMode{manage.AcceptAddEffects, manage.AcceptSwitchToList, manage.AcceptTemporary}
	}
	m.requestChoice = c
	m.clearMessages()
	return nil
}

// updateRequestChoice handles a key on the choice or, once a duration is chosen, on its confirmation.
func (m *Model) updateRequestChoice(key tea.KeyPressMsg) tea.Cmd {
	c := m.requestChoice
	mode := c.modes[c.cursor]
	switch {
	case keyIs(key, actBack) && c.limit != "":
		c.limit = ""
	case keyIs(key, actBack):
		m.requestChoice = nil
	case keyIs(key, actUp) && c.limit == "":
		c.cursor = max(c.cursor-1, 0)
	case keyIs(key, actDown) && c.limit == "":
		c.cursor = min(c.cursor+1, len(c.modes)-1)
	case !keyIs(key, actEnter) && !keyIs(key, actYes):
	case mode == manage.AcceptTemporary && c.limit == "":
		choices, shown := limitChoices()
		m.openDurationList(tr(tRequestOptTemporary), choices, shown, func(choice string) { c.limit = choice })
	default:
		in := manage.RequestDecision{RequestSelection: c.selection, Action: manage.RequestAccept, Mode: mode}
		if c.limit != "" {
			// The list hands over only what reads, and the core refuses a decision without a span.
			in.Span, _ = manage.ParseLimit(c.limit)
		}
		return m.decideRequest(in)
	}
	return nil
}

// requestChoiceView is the choice of how to accept, each way with what it does.
func (m *Model) requestChoiceView(r manage.OpenRequest) string {
	c := m.requestChoice
	switch {
	case removes(r):
		return m.requestRemoveChoiceView(r)
	case c.limit != "":
		return m.requestLimitView(r)
	}
	consequence := tr(tRequestChoiceConsequence)
	if !c.preview.ByEffects {
		consequence = tr(tRequestChoiceList)
	}
	view := func(details []string) string {
		return m.questionText(question{
			title:       tr(tRequestChoiceTitle, m.logText(r.Connection)),
			consequence: consequence,
			details:     append(details, m.acceptNotes(c.preview)...),
		})
	}
	text := view(m.acceptWays(true))
	if lipgloss.Height(text) > m.height {
		return view(m.acceptWays(false))
	}
	return text
}

// acceptWays are the ways to accept. Where all their consequences have no room, only the marked way shows its own.
func (m *Model) acceptWays(all bool) []string {
	c := m.requestChoice
	var lines []string
	for i, mode := range c.modes {
		cursor := "  "
		if i == c.cursor {
			cursor = "> "
		}
		title, follow := acceptModeText(mode, c.preview)
		lines = append(lines, m.indented(cursor+"("+radioMark(i == c.cursor)+") "+title))
		if !all && i != c.cursor {
			continue
		}
		for _, line := range follow {
			lines = append(lines, m.indentedWith(styles.hint, "      "+line))
		}
	}
	if len(c.preview.AddEffectsBlockedBy) > 0 {
		lines = append(lines, m.indentedWith(styles.warning, tr(tRequestAddBlocked, m.logText(c.preview.AddEffectsBlockedBy[0]))))
	}
	return lines
}

// acceptModeText is the title of a way to accept and what follows from it.
func acceptModeText(mode manage.AcceptMode, p manage.RequestPreview) (title string, follow []string) {
	switch mode {
	case manage.AcceptTemporary:
		return tr(tRequestOptTemporary), []string{tr(tRequestTemporaryFollow)}
	case manage.AcceptSwitchToList:
		return tr(tRequestOptSwitch), []string{tr(tRequestSwitchFollow, p.SwitchTools)}
	case manage.AcceptAddEffects:
		for _, g := range p.AddEffects {
			follow = append(follow, tr(tRequestAddGain, string(g.Effect), g.Tools))
		}
		return tr(tRequestOptAdd), follow
	}
	return tr(tRequestOptLasting), []string{tr(tRequestLastingFollow)}
}

// acceptNotes are what holds for every way to accept: the tools below a prefix that stay out, and the approval.
func (m *Model) acceptNotes(p manage.RequestPreview) []string {
	var notes []string
	if len(p.Uncovered) > 0 {
		notes = append(notes, m.indentedWith(styles.warning, tr(tRequestUncovered, m.firstOf(p.Uncovered, 3))))
	}
	if note := requestApprovalNote(p); note != "" {
		notes = append(notes, m.indentedWith(styles.hint, note))
	}
	return notes
}

// firstOf joins the first n of names and says how many more there are.
func (m *Model) firstOf(names []string, n int) string {
	if len(names) <= n {
		return m.logText(strings.Join(names, ", "))
	}
	return m.logText(strings.Join(names[:n], ", ")) + tr(tRequestAndMore, len(names)-n)
}

// limitViewRest is the number of rows the confirmation of a limited time needs beside its tools and notes: the
// title, the end and what stays, each on up to two rows.
const limitViewRest = 6

// requestLimitView is the confirmation of accepting for a limited time: the tools, the end if accepted now, and
// that everything else stays.
func (m *Model) requestLimitView(r manage.OpenRequest) string {
	c, now := m.requestChoice, m.timeNow()
	span, _ := manage.ParseLimit(c.limit)
	end := untilText(config.TemporaryTool{Until: manage.LimitEnd(now, span)}, now)
	var details []string
	notes := m.acceptNotes(c.preview)
	room := max(m.height-limitViewRest-lipgloss.Height(strings.Join(notes, "\n")), 3)
	for i, entry := range c.preview.Entries {
		if i == room-1 && len(c.preview.Entries) > room {
			details = append(details, m.indented("  "+tr(tRequestMoreTools, len(c.preview.Entries)-i)))
			break
		}
		details = append(details, m.indentedWith(styles.active, "  "+m.logText(m.toolEntryLabel(r.Provider, entry.Tool))))
	}
	details = append(details, m.indented(tr(tRequestLimitRest)))
	return m.questionText(question{
		title:       tr(tRequestLimitTitle, m.logText(r.Connection)),
		consequence: tr(tRequestLimitUntil, c.limit, end),
		details:     append(details, notes...),
	})
}

// acceptedUntil is the part of the status that names the end of what was accepted for a limited time.
func (m *Model) acceptedUntil(res manage.RequestDecisionResult) string {
	if res.Until == "" {
		return ""
	}
	return ", " + tr(tLimitUntil, untilText(config.TemporaryTool{Until: res.Until}, m.timeNow()))
}
