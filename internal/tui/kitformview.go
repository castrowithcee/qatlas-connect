package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/helptopics"
	kithelp "github.com/castrowithcee/qatlas-kit/helptopics"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// formArea draws the rows of the open form above tail, what the form screen shows below them.
func (m *Model) formArea(tail string) string {
	m.syncKitForm()
	if m.kf == nil {
		return ""
	}
	return m.kitFormView(tail)
}

// formMinRows is the room the rows of a form need with the save bar below them.
const formMinRows = 8

// formTail is what the form screen shows below its rows: the note of a copy, the question of a payload field,
// where the secret of a connection goes, the warnings and the key hint. Where the note and the warnings would
// leave the rows less than formMinRows, one line of them stays, and the explanation of a row then holds them
// whole, see rowDetail. Where the secret goes is never cut.
func (m *Model) formTail() string {
	copied, warnings := m.formCopyNote(), m.kitFormWarnings()
	ask := ""
	if m.payloadRemoveAsk {
		ask = "\n" + m.wrapped(styles.warning, tr(tFormRemoveTheField, m.shownLabel(m.fields[m.focus].label))) + "\n"
	}
	var kept, lines []string
	if where := m.secretGoesTo(); where != "" && m.kitFormUsed() {
		kept = append(kept, m.wrapped(styles.hint, where))
	}
	lines = slices.Clone(kept)
	for _, w := range warnings {
		lines = append(lines, m.wrapped(styles.warning, w.text))
	}
	var b strings.Builder
	if copied != "" {
		b.WriteString("\n" + m.wrapped(styles.hint, copied) + "\n")
	}
	b.WriteString(ask)
	switch below := strings.Join(lines, "\n"); {
	case below == "":
	case m.height < noticeMinHeight:
		// Short terminals keep the lines without the free ones around them, which the form needs.
		b.WriteString(below)
	default:
		b.WriteString("\n" + below + "\n")
	}
	above := m.formTop - m.workspaceTop()
	m.formTight = m.height-above-strings.Count(b.String()+m.notes(), "\n")-1 < formMinRows
	m.tailCut = m.formTight && (copied != "" || len(warnings) > 0)
	if !m.tailCut {
		return b.String() + m.keyHint(m.formScreenKeys())
	}
	style, text := styles.hint, copied
	if len(warnings) > 0 {
		at := max(slices.IndexFunc(warnings, func(w formWarning) bool { return w.row == m.focus }), 0)
		style, text = styles.warning, warnings[at].text
	}
	kept = append(kept, style.Render(ansi.Truncate(text, m.usable(0), "…")))
	return ask + strings.Join(kept, "\n") + m.keyHint(m.formScreenKeys())
}

// formCopyNote is the note of a copy that the open form shows below its rows, empty for every other form.
func (m *Model) formCopyNote() string {
	if m.copyFrom == "" || m.editing != "" || m.wizard != nil {
		return ""
	}
	return m.copyNote()
}

// formWarning is the warning of a row, named by its label.
type formWarning struct {
	row  int
	text string
}

// kitFormWarnings are the warnings of the rows of a kit form, which stand whether or not their row is focused;
// the kit form has no place for them, so they stand below it.
func (m *Model) kitFormWarnings() []formWarning {
	if !m.kitFormUsed() {
		return nil
	}
	var out []formWarning
	for i, f := range m.fields {
		if warning := m.rowWarning(f); warning != "" && !f.hidden {
			out = append(out, formWarning{i, m.shownLabel(f.label) + ": " + warningLine(m.logText(warning))})
		}
	}
	return out
}

// kitFormView draws the kit form in the room the workspace leaves between the title and tail with the notes,
// and keeps its click targets and the one of the info mark.
func (m *Model) kitFormView(tail string) string {
	// The form takes every line down to tail and the notes; only a tail needs the line break before it, the
	// notes bring their own.
	sep := ""
	if tail != "" {
		sep = "\n"
	}
	height := m.height - (m.formTop - m.workspaceTop()) - strings.Count(tail, "\n") - strings.Count(m.notes(), "\n") - len(sep)
	// The steps of the guided setup stand beside the form as plain text where the terminal has room for them.
	steps, left := "", 0
	if m.stepListFits(0) {
		steps, left = m.stepList()
		left++
	}
	view, targets := m.kf.form.View(styles.Styles, m.width-left, max(height, 1))
	m.toastClearance = m.height - (m.formTop - m.workspaceTop()) - height + m.kf.form.SaveBarRows(m.width-left)
	if steps != "" {
		view = lipgloss.JoinHorizontal(lipgloss.Top, steps, " ", view)
	}
	if !m.backdrop && !m.tooSmall {
		m.listTargets = append(m.listTargets, kittui.OffsetTargets(targets, left, m.formTop)...)
		m.hitKitInfoMark(view)
	}
	return view + sep
}

// hitKitInfoMark makes the info mark of the focused row's hint clickable, as the info key. The hint may stand
// in the panel of a section, so the mark is the first one on a line, not one that ends it.
func (m *Model) hitKitInfoMark(view string) {
	if m.focus < 0 || m.focus >= len(m.fields) || !strings.HasSuffix(m.kitHint(string(m.kitRowID(m.focus))), infoMark) {
		return
	}
	for row, line := range strings.Split(ansi.Strip(view), "\n") {
		if at := strings.Index(line, infoMark); at >= 0 {
			x := ansi.StringWidth(line[:at]) + 1
			m.addHit(x, m.formTop+row, x+len(infoMark)-1, m.formTop+row+1, func() tea.Cmd {
				m.openInfo()
				return nil
			})
			return
		}
	}
}

// kitFormPane is the explanation of the focused row in the pane beside the kit form. A row without one
// leaves the frame empty, so the width stays.
func (m *Model) kitFormPane(width, height int) (string, []kittui.Target) {
	s := m.infoSubject()
	if s.empty() {
		return strings.Join(styles.Styles.Panel(tr(tFormHelpTitle), "", nil, width, height, false), "\n"), nil
	}
	if m.kitPane == nil {
		e, err := newExplanation(s)
		if err != nil {
			m.fail = err.Error()
			return "", nil
		}
		m.kitPane = e
	} else if err := m.kitPane.SetItem(s.item()); err != nil {
		m.fail = err.Error()
	}
	return m.kitPane.Pane(styles.Styles, width, height)
}

// wheelKitPane scrolls the explanation pane beside the kit form under the wheel, without moving the focus.
func (m *Model) wheelKitPane(r kittui.MouseResult) bool {
	if m.kitPane == nil || r.Zone != kittui.ZoneDetail || m.screen != screenForm || m.kf == nil || !m.paneShown() {
		return false
	}
	m.touchAdminSessionIfActive()
	m.kitPane.Wheel(r.WheelSteps)
	return true
}

// formKey hands a key on the form screen to the kit form.
func (m *Model) formKey(key tea.KeyPressMsg) tea.Cmd {
	m.syncKitForm()
	if m.payloadSaving || m.payloadRemoveAsk {
		// A payload form being saved takes no key, and its question about a field takes the answers.
		return m.payloadFormKey(key)
	}
	if m.kf == nil {
		// A form without a row the kit form can hold only leaves.
		if keyIs(key, actBack) {
			return m.kitFormAct(actBack)
		}
		return nil
	}
	onRow := !m.formButtonFocused() && !m.kf.form.Open()
	if onRow && m.takeRowKey(key) {
		return nil
	}
	var act action
	handled := true
	text, isPaste := pasted(key)
	switch typed, isKey := inputMsg(key).(tea.KeyPressMsg); {
	case isPaste:
		m.kf.form.Paste(text)
	case isKey && m.kf.form.Input() == kittui.InputText:
		// Alt with a character the field binds nothing to types it, as in every text field of the editor.
		act, handled = m.kf.form.Update(typed)
	default:
		act, handled = m.kf.form.Update(key)
	}
	cmd := m.pullKitForm()
	if !handled && onRow {
		cmd = tea.Batch(cmd, m.rowKeyLeft(key))
	}
	return tea.Batch(cmd, m.kitFormAct(act))
}

// rowKeyLeft runs a key the kit form left to the focused row: the delete key removes the stored secret of a
// role row and the own binding of a key row.
func (m *Model) rowKeyLeft(key tea.KeyPressMsg) tea.Cmd {
	switch f := m.fields[m.focus]; f.kind {
	case fieldSecret:
		return m.secretRowKey(f.label, key)
	case fieldCerts:
		return m.certsRowKey(key)
	case fieldKey:
		if m.removeKeyRowBinding(key) {
			m.syncKitForm()
		}
	}
	return nil
}

// kitFormAct runs what the kit form answered a key or a click with: F2 saves from any row and back leaves,
// both with every question the keys ask; in the guided setup they go to the next and the previous step.
// Enter on a list row opens its editor.
func (m *Model) kitFormAct(act action) tea.Cmd {
	switch {
	case act == actSave && m.wizard != nil:
		m.setupNext()
		return nil
	case act == actBack && m.wizard != nil:
		return m.setupEsc()
	case act == actSave:
		return m.submit()
	case act == actBack:
		return m.requestLeave()
	case act == actEnter:
		return m.openListEditor()
	}
	return nil
}

// openListEditor opens the editor of the focused list row: the provider table, the picker of a tool list,
// the screen of a target or path list, or the masked prompt of a role row; an action row runs its flow.
func (m *Model) openListEditor() tea.Cmd {
	switch f := m.fields[m.focus]; f.kind {
	case fieldVaultAction:
		return m.runVaultActionField(f.action)
	case fieldSecret:
		enter, _ := keyOf(actEnter)
		return m.secretRowKey(f.label, enter)
	case fieldProvider:
		m.openProviderTable()
	case fieldToolList:
		m.openPicker()
	case fieldTargets:
		m.openTargets()
	case fieldPaths:
		m.openPaths()
	case fieldCerts:
		enter, _ := keyOf(actEnter)
		return m.certsRowKey(enter)
	}
	return nil
}

// clickKitForm is a click on a target the kit form drew: a row takes the focus, a list row also opens its
// editor, a value of an open list is taken, a section is entered and a button acts as its key. False for a
// target of another part, such as the form of a log filter.
func (m *Model) clickKitForm(r kittui.MouseResult) (tea.Cmd, bool) {
	if r.Zone == kittui.ZoneForm && m.kf != nil && m.pagePreview() {
		return m.clickPagePreview(r), true
	}
	if r.Zone != kittui.ZoneForm || m.kf == nil || m.screen != screenForm {
		return nil, false
	}
	m.touchAdminSessionIfActive()
	return m.clickOpenForm(r), true
}

// clickOpenForm hands a click to the kit form of the form screen.
func (m *Model) clickOpenForm(r kittui.MouseResult) tea.Cmd {
	if !m.formClickable() {
		return nil
	}
	act, _ := m.kf.form.Click(r)
	cmd := m.pullKitForm()
	cmd = tea.Batch(cmd, m.kitFormAct(act))
	// As after a key, the profile row shows what the ticks now are.
	if m.screen == screenForm {
		m.syncProfile()
	}
	return cmd
}

// clickPagePreview is a click on the preview of a settings page: as the first way into it from the tab line,
// it only moves the focus into the form, to the row it hit. The kit form acts on the click as on any other, so
// it is built anew on that row, which leaves no list open, no capture running and no action started.
func (m *Model) clickPagePreview(r kittui.MouseResult) tea.Cmd {
	m.touchAdminSessionIfActive()
	m.screen = screenForm
	m.clearMessages()
	m.kf.form.Click(r)
	m.focus = m.kitFocus()
	m.kf = nil
	m.syncKitForm()
	return nil
}

// wheelKitForm turns the wheel over the kit form, which moves the focus as up and down do, or over the pane
// beside it, which scrolls; false where the notch is over neither.
func (m *Model) wheelKitForm(r kittui.MouseResult) (tea.Cmd, bool) {
	if m.wheelKitPane(r) {
		return nil, true
	}
	if m.kf == nil || r.Zone != kittui.ZoneForm || !m.formClickable() {
		return nil, false
	}
	m.touchAdminSessionIfActive()
	m.kf.form.Wheel(r.WheelSteps)
	return m.pullKitForm(), true
}

// formKeysText is the key text of the form screen: what enter does on the focused button or in an open list
// of values of the kit form, else the keys of the focused row.
func (m *Model) formKeysText() string {
	m.syncKitForm()
	if m.kf == nil {
		return m.formScreenKeys()
	}
	save, back := "{enter} save", "{enter} discard"
	switch {
	case m.wizard != nil:
		// A step of the guided setup goes on to the next one instead of saving.
		save, back = "{enter} next", "{enter} back"
	case m.section == sectionTokens:
		save = "{enter} create"
	}
	switch act, onButton := m.kf.form.FocusedButton(); {
	case onButton && act == actSave:
		return save + " · {next} next field"
	case onButton:
		return back + " · {next} next field"
	case m.kf.form.Open():
		return "{enter} choose · {back} close · {up}/{down} move"
	}
	return m.formScreenKeys()
}

// formTyping reports whether the focused row of the open form takes typed text.
func (m *Model) formTyping() bool {
	if m.payloadRemoveAsk || m.payloadSaving || m.focus >= len(m.fields) {
		return false
	}
	if m.kf != nil {
		return m.kf.form.Input() == kittui.InputText
	}
	f := m.fields[m.focus]
	return f.takesText() && !f.readOnly
}

// formSectionTerms relates a form section to the term whose first sentence is its lead.
var formSectionTerms = map[string]string{
	secService: "term.service", secCredential: "term.credential", secTargets: "term.target",
	secTools: "term.profile", secAccess: "term.effect",
}

// sectionLead is the line under the title of a section: the first sentence of the term the section is about.
func (m *Model) sectionLead(name string) string {
	id := formSectionTerms[name]
	if name == secGeneral && m.section == sectionConnections && m.wizard == nil {
		id = "term.connection"
	}
	if id == "" {
		return ""
	}
	term, ok := kithelp.LookupTerm(helptopics.Terms(), id)
	if !ok {
		return ""
	}
	text := termText(term)
	if i := strings.Index(text, ". "); i > 0 {
		text = text[:i+1]
	}
	return text
}

// formTitle is the title line of a form: the title at the left and, where an entry is edited, its name and
// state at the right.
func (m *Model) formTitle(what string) string {
	title := styles.title.Render(what)
	if m.editing == "" || m.wizard != nil || m.section.isPage() {
		return title
	}
	right := m.editing
	if m.section == sectionConnections {
		state := m.fieldValue(stateLabel)
		kind := statusDim
		if state == stateActive {
			kind = statusOK
		}
		right += "  " + statusMark(kind, valueText(stateLabel, state))
	}
	room := m.usable(0) - lipgloss.Width(what) - 2
	if lipgloss.Width(right) > room {
		return title
	}
	return title + strings.Repeat(" ", room+2-lipgloss.Width(right)) + right
}
