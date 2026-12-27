package tui

import (
	"regexp"
	"slices"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/tui"
)

// The key line of a screen is data before it is drawn: screenKeyText is the text that names what the screen
// does, keyHints the same line as the kit's hints, which the frame draws as the action bar. The views draw from the same functions, so the two
// cannot drift apart.

// Key texts that more than one view draws.
const (
	keysBackOnly      = "{back} back · {command} cmds · {help} help"
	keysScroll        = "{up}/{down} scroll · "
	keysTokenDetail   = "{reveal} reveal/hide · {delete} revoke · {back} back · {command} cmds · {help} help"
	keysRequestBody   = "{up}/{down} move · {space} tick · {tickall} all or none · {yes} accept · {decline} decline · {block} block · {back} back · {command} cmds · {help} help"
	keysRequestChoice = "{up}/{down} choose · {enter} accept · {back} back · {command} cmds · {help} help"
	keysRequestLimit  = "{enter} accept · {back} back · {command} cmds · {help} help"
	keysLogDetail     = "{back} back · {area} section · {command} cmds · {help} help"

	keysExportSelect = "{up}/{down} move · {space} tick · {search} filter · {save} or {enter} next · {back} cancel · {command} cmds · {help} help"
	keysExportMode   = "{up}/{down} move · {save} or {enter} choose · {back} back · {command} cmds · {help} help"

	keysExportCopy      = "{save} copy · {back} back · {up}/{down} scroll · {command} cmds · {help} help"
	keysTransferPreview = "{save} write · {back} back · {up}/{down} scroll · {command} cmds · {help} help"
	keysTransferDone    = "{enter} or {back} done · {up}/{down} scroll · {command} cmds · {help} help"

	keysImportMode    = "{up}/{down} move · {save} or {enter} preview · {back} back · {command} cmds · {help} help"
	keysImportNothing = "{back} back · {up}/{down} scroll · {command} cmds · {help} help"
	keysImportNext    = "{enter}, {save} or {back} next question · {up}/{down} scroll · {command} cmds · {help} help"
	keysImportApprove = "{yes} approve · {no}/{back} not now, nothing is approved · {up}/{down} scroll · {command} cmds · {help} help"
	keysImportDelete  = "{yes} delete the file · {no}/{back} keep it · {up}/{down} scroll · {command} cmds · {help} help"
)

// keysRequestRemoveBody is the key text of a request to remove tools, which is accepted or declined, never blocked.
// keysRequestCreateBody is the key text of a request to create a connection: accepted by the setup or declined,
// never blocked, and with no tool to tick. A request that no longer passes the core's check can only be declined.
const (
	keysRequestCreateBody        = "{up}/{down} move · {yes} accept · {decline} decline · {back} back · {command} cmds · {help} help"
	keysRequestCreateDeclineBody = "{up}/{down} move · {decline} decline · {back} back · {command} cmds · {help} help"
)

const keysRequestRemoveBody = "{up}/{down} move · {space} tick · {tickall} all or none · {yes} accept · {decline} decline · {back} back · {command} cmds · {help} help"

// screenKeyText is the key text the current screen puts in the action bar, known before anything is drawn. A
// screen that a modal dialog covers draws its keys in the dialog, so this is the line of the workspace form.
func (m *Model) screenKeyText() string {
	var text string
	m.asDrawn(func() { text = m.workspaceKeys() })
	if text == "" {
		return ""
	}
	if m.menuReachable() {
		text = strings.Replace(text, " · {command}", " · {menu} menu · {command}", 1)
	}
	if m.updateReachable() {
		text = strings.Replace(text, " · {command}", " · {update} update · {command}", 1)
	}
	return m.withCopyKeyShown(m.withInfoKey(text))
}

// screenPosition is the position in the list of the current screen that the footer shows at its right end,
// known before anything is drawn.
func (m *Model) screenPosition() string {
	var pos string
	m.asDrawn(func() { pos = m.logPosition() })
	return pos
}

// asDrawn runs build in the room the current screen is drawn in; a terminal too small for the frame draws no
// screen.
func (m *Model) asDrawn(build func()) {
	if m.quitting || m.terminalTooSmall() {
		return
	}
	if m.paneShown() {
		// The screen draws beside its pane, in less width, and the pane changes what its keys cost.
		full, in := m.width, m.inPane
		m.width, m.inPane = full-helpPaneWidth, true
		defer func() { m.width, m.inPane = full, in }()
	}
	build()
}

// workspaceKeys is the key text of the current screen before the keys every screen adds.
func (m *Model) workspaceKeys() string {
	screen := m.screen
	if m.pagePreview() {
		screen = screenForm
	}
	switch screen {
	case screenNav, screenList:
		switch m.section {
		case sectionLogs:
			return m.logsKeys()
		case sectionOverview:
			return m.overviewKeys()
		}
		return m.listOrStoreKeys()
	case screenLogs:
		return m.logsKeys()
	case screenLogDetail:
		return m.logDetailKeys()
	case screenSelftest:
		if m.st == nil {
			return ""
		}
		return m.selftestKeys()
	case screenTargets:
		switch {
		case m.targetPick != nil:
			return m.pickKeys()
		case m.targetAdd != nil:
			return m.addKeys()
		}
		return m.targetKeys()
	case screenPaths:
		return m.pathKeys()
	case screenFindings:
		return m.findingsKeys()
	case screenTransfer:
		if m.imp != nil {
			return m.importKeyText()
		}
		return m.exportKeys()
	case screenForm:
		if m.fields == nil {
			return ""
		}
		return m.formKeysText()
	case screenConfirm:
		return m.confirmKeys()
	case screenSummary:
		if m.wizard == nil {
			return ""
		}
		if _, _, _, _, _, scrolls := m.summaryParts(); scrolls {
			return keysScroll + m.summaryKeys()
		}
		return m.summaryKeys()
	}
	return ""
}

// logsKeys is the key text of the Logs screen.
func (m *Model) logsKeys() string { return m.logKeys() }

// confirmKeys is the key text of the three detail screens of screenConfirm; its questions are dialogs, which
// name their own keys.
func (m *Model) confirmKeys() string {
	switch {
	case m.requestDetail != "":
		if _, ok := m.requestByID(m.requestDetail); !ok {
			return keysBackOnly
		}
		if c := m.requestChoice; c != nil && c.limit != "" {
			return keysRequestLimit
		} else if c != nil {
			return keysRequestChoice
		}
		if r, _ := m.requestByID(m.requestDetail); removes(r) {
			return keysRequestRemoveBody
		} else if creates(r) {
			return m.createKeys()
		}
		return keysRequestBody
	case m.approvalDetail != "":
		return m.approvalDetailKeys()
	case m.tokenDetail != "":
		if _, ok, unavailable := m.tokenByName(m.tokenDetail); !ok || unavailable != "" {
			return keysBackOnly
		}
		return keysTokenDetail
	}
	return ""
}

// approvalDetailKeys is the key text of the detail of an approval: a body taller than the room gains the
// scroll keys.
func (m *Model) approvalDetailKeys() string {
	change, ok := m.approvalChange(m.approvalDetail)
	if !ok {
		return keysBackOnly
	}
	lines := len(m.approvalBody(change))
	keys := m.approvalKeys(change, lines)
	room := m.height - m.detailChrome() - 1
	if lines > room {
		room = m.height - m.detailChrome() - 2
	}
	if lines > max(room, 1) {
		return keysScroll + keys
	}
	return keys
}

var (
	hintLead        = regexp.MustCompile(`^\{[\w.]+\}((?:/|, | or | oder )\{[\w.]+\})*`)
	hintPlaceholder = regexp.MustCompile(`\{([\w.]+)\}`)
)

// hintParts splits the raw text of a key group into the actions its leading key placeholders name and the
// label after them: "{enter}/{edit} edit" is enter and edit with the label "edit", "{enter} or {back} done"
// is enter and back with "done". A group that starts with no placeholder is a label alone.
func hintParts(raw string) (actions []action, label string) {
	lead := hintLead.FindString(raw)
	for _, name := range hintPlaceholder.FindAllStringSubmatch(lead, -1) {
		actions = append(actions, action(name[1]))
	}
	return actions, strings.TrimPrefix(raw[len(lead):], " ")
}

// hintLabelID is the ID of the label of a footer group of the catalog: the text of the group without its keys.
func hintLabelID(group string) textID { return textID("hint." + group) }

// keyHints is a key text as the kit's hints: a group with a key is a button of the action bar, one without is
// text of the footer. A group of several keys becomes one hint per key, which Keymap.Hints folds into one button
// again by their shared label. The help group stays at every width; navigation is no button and stands in the
// action overview and the help alone, which the kit sees to. A screen
// that reads text names only keys it acts on before the text, so its hints name them while it types; the
// help, command and info keys follow their own reach.
func (m *Model) keyHints(text string) []kit.Hint {
	t := translator(infoExtraLabel() != "" && !m.infoReachable())
	typed := func(a action) bool {
		switch a {
		case actHelp, actCommand:
			return m.helpReachable()
		case actInfo:
			return m.infoReachable()
		}
		return true
	}
	resolved := strings.Split(footerResolve(t, text), " · ")
	var hints []kit.Hint
	seen := map[string]bool{}
	for i, group := range strings.Split(text, " · ") {
		if group == "" || seen[resolved[i]] {
			continue
		}
		seen[resolved[i]] = true
		raw, inCatalog := t.Find(footerID(group))
		if !inCatalog {
			// A group built from a name has no catalog text: it stands as written, like the footer draws it.
			raw = group
		}
		actions, label := hintParts(raw)
		labelID := textID(label)
		if inCatalog && label != "" {
			labelID = hintLabelID(group)
		}
		rank, moves := hintRank(actions, i)
		if len(actions) == 1 && listMove(actions[0], label) {
			// The up and down keys of a list stand apart, each with the kit's label, and move.
			rank, moves = footerNavigate+i, true
		}
		kind := kit.HintNormal
		switch {
		case rank == footerHelp:
			kind = kit.HintAlways
		case moves:
			kind = kit.HintNavigation
		}
		if len(actions) == 0 {
			hints = append(hints, kit.Hint{Label: labelID, Priority: rank, Kind: kind})
		}
		for _, a := range actions {
			hints = append(hints, kit.Hint{Action: a, Label: labelID, Priority: rank, Kind: kind, WhileTyping: typed(a)})
		}
	}
	// A screen that names no keys at all gets the help key.
	if len(hints) == 0 && keyLabel(actHelp) != "" {
		hints = append(hints, kit.Hint{Action: actHelp, Label: tHeaderHelp, Priority: footerHelp, Kind: kit.HintAlways, WhileTyping: typed(actHelp)})
	}
	return hints
}

// listMove reports whether a group of action a and label is the up or down hint of a list (see listHintText).
func listMove(a action, label string) bool {
	return (a == actUp && label == tr(kit.TextKeyUp)) || (a == actDown && label == tr(kit.TextKeyDown))
}

// Ranks of the groups of a key line: the lower, the further left its button stands in the action bar and the
// longer it stays where the bar runs short. The groups of a screen itself keep the order of its text; what acts
// on many screens comes after them.
const (
	footerHelp     = 0 // never dropped
	footerPrimary  = 1 // enter and y
	footerSave     = 2
	footerBack     = 3 // also n
	footerOthers   = 10
	footerUpdate   = 600
	footerLock     = 610
	footerCommand  = 620
	footerInfo     = 700
	footerCopy     = 710
	footerMenu     = 720
	footerQuit     = 730
	footerNavigate = 1000 // no button
)

// actionRanks are the ranks of the actions that do not keep the place their screen gives them.
var actionRanks = map[action]int{
	actHelp: footerHelp, actEnter: footerPrimary, actYes: footerPrimary, actSave: footerSave, actBack: footerBack,
	actNo: footerBack, actUpdate: footerUpdate, actLock: footerLock, actCommand: footerCommand, actInfo: footerInfo,
	actCopy: footerCopy, actMenu: footerMenu, actQuit: footerQuit,
}

// hintRank is the rank of a group of actions, the lowest of its actions, and whether it only moves through the
// screen or to another area, which is no button.
func hintRank(actions []action, index int) (rank int, moves bool) {
	if movesFocus(actions) {
		return footerNavigate + index, true
	}
	if len(actions) == 0 {
		return footerOthers + index, false
	}
	rank = footerNavigate
	for _, a := range actions {
		r, ok := actionRanks[a]
		if !ok {
			r = footerOthers + index
		}
		rank = min(rank, r)
	}
	return rank, false
}

// movesFocus reports whether a group of actions names moving through the screen: a pair of arrows or of page
// keys, or a key that leads to another field or area, whatever else stands beside it.
func movesFocus(actions []action) bool {
	if slices.ContainsFunc(actions, func(a action) bool { return a == actNext || a == actPrev || a == actArea }) {
		return true
	}
	for _, pair := range [][]action{{actUp, actDown}, {actLeft, actRight}, {actPageUp, actPageDown}, {actHome, actEnd}} {
		if len(actions) >= 2 && slices.Equal(actions[:2], pair) {
			return true
		}
	}
	return false
}

// rareActions stand in the action overview alone: what they do reaches far or is seldom wanted.
var rareActions = []action{actReveal, actRevert, actSessions}

// barHintsOf are the hints of a key text the frame draws: the buttons of the action bar and the text of the footer.
func (m *Model) barHintsOf(text string) []kit.Hint {
	return slices.DeleteFunc(m.keyHints(text), func(h kit.Hint) bool {
		return slices.Contains(rareActions, h.Action) || h.Action == actBack && m.backToTabs(h.Label)
	})
}

// backToTabs reports whether the back hint with label only leads from the rows of an area to its tab line, which
// is one click away and no way back.
func (m *Model) backToTabs(label textID) bool {
	if tr(label) != tr(kit.TextKeyBack) {
		return false
	}
	switch m.screen {
	case screenNav, screenList:
		return m.list.Query() == ""
	case screenLogs:
		return m.logs.list.Query() == ""
	}
	return false
}
