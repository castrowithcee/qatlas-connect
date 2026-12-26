package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// What just happened stands in the kit's toast and goes by itself. What still needs the person, an error or a
// warning, stands in the workspace as the kit's notice until the next action drops it (see notes).

// say shows text as an information, in place of the toast that stands.
func (m *Model) say(text string) { m.setToast(kittui.MessageStatus, text) }

// done shows text as a success.
func (m *Model) done(text string) { m.setToast(kittui.MessageResult, text) }

// toastPerRune gives a long sentence more time than the kit's default, so it can be read to its end.
const toastPerRune = 60 * time.Millisecond

func (m *Model) setToast(kind kittui.MessageKind, text string) {
	m.toast = kittui.Toast{Kind: kind, Text: text, Shown: m.timeNow(),
		Duration: max(kittui.ToastDuration, time.Duration(len([]rune(text)))*toastPerRune)}
}

// warn shows text as a warning that stays.
func (m *Model) warn(text string) { m.toast, m.warning = kittui.Toast{}, text }

// addSaid adds text to what was said last, which keeps its place.
func (m *Model) addSaid(text string) {
	if m.warning != "" {
		m.warning += text
		return
	}
	m.setToast(m.toast.Kind, strings.TrimPrefix(m.toast.Text+text, "; "))
}

// addWarned adds a warning to what was said last, all of which stays then.
func (m *Model) addWarned(text string) { m.warn(strings.TrimPrefix(m.said()+text, "; ")) }

// addWarning adds a warning from the connection log (see manage.Service.RecordConnections) to what was said last,
// once where several actions in a row report the same.
func (m *Model) addWarning(warning string) {
	if warning != "" && !strings.Contains(m.said(), warning) {
		m.addWarned("; " + warning)
	}
}

// said is the warning that stays or, without one, the text of the toast.
func (m *Model) said() string {
	if m.warning != "" {
		return m.warning
	}
	return m.toast.Text
}

// unsay takes the toast and the warning away.
func (m *Model) unsay() { m.toast, m.warning = kittui.Toast{}, "" }

// toastTickEvery moves the bar of the toast, which the kit leaves to the program.
const toastTickEvery = 100 * time.Millisecond

type toastTickMsg struct{}

// program is the editor as Bubble Tea runs it: it draws again on a tick while a toast stands, and only then.
type program struct {
	*Model
	ticking bool
}

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if _, tick := msg.(toastTickMsg); tick {
		p.ticking = false
	} else {
		_, cmd = p.Model.Update(msg)
	}
	now := p.timeNow()
	switch {
	case !p.toast.Active(now):
		p.toast = kittui.Toast{}
	case !p.ticking:
		p.ticking = true
		cmd = tea.Batch(cmd, tea.Tick(toastTickEvery, func(time.Time) tea.Msg { return toastTickMsg{} }))
	}
	return p, cmd
}

// withToast draws the toast over view, the whole screen. The kit draws it over an open window only in its own
// window stack, so the rows of the workspace go through a frame of their own, whatever stands in them.
func (m *Model) withToast(view string) string {
	spec := m.shownSpec
	spec.Toast, spec.Now, spec.ToastClearance = m.toast, m.timeNow(), m.toastClearance
	frame := m.kitFrame()
	room := frame.Workspace(spec)
	rows := strings.Split(view, "\n")
	if m.tooSmall || !spec.Toast.Active(spec.Now) || len(rows) < room.Y+room.Height {
		return view
	}
	shown := rows[room.Y : room.Y+room.Height]
	spec.Workspace = strings.Join(shown, "\n")
	drawn, targets := frame.Render(styles.Styles, spec)
	copy(shown, strings.Split(drawn, "\n")[room.Y:])
	for _, t := range targets {
		if t.Item == kittui.ItemToast {
			m.toastTargets = append(m.toastTargets, t)
		}
	}
	return strings.Join(rows, "\n")
}

// noticeMinHeight is the height of the workspace from which an error or a warning stands in a card; below it
// the text alone keeps the rows.
const noticeMinHeight = tableFrameMinHeight

// notes are the lines under every editor screen: what is still running, and the error or the warning that stays.
func (m *Model) notes() string {
	var b strings.Builder
	running := []string{m.busy, m.probing}
	if m.versionsLoading {
		running = append(running, tr(tVersionsLoading))
	}
	for _, note := range running {
		if note != "" {
			b.WriteString("\n\n" + m.wrapped(styles.hint, tr(tNoteRunning, note)))
		}
	}
	if m.fields == nil || m.screen == screenSummary {
		// A refused deletion has no form to stand above, nor has the summary of the setup.
		if other := m.otherProblems(); other != "" {
			b.WriteString("\n\n" + strings.TrimRight(other, "\n"))
		}
	}
	if m.fail != "" {
		b.WriteString(m.notice(kittui.NoticeError, tr(tNoteError, m.fail)))
	}
	if m.warning != "" {
		b.WriteString(m.notice(kittui.NoticeWarning, m.warning))
	}
	return b.String()
}

// notice is the card of an error or a warning, whose title is the whole text, so there is nothing to fold.
func (m *Model) notice(kind kittui.NoticeKind, text string) string {
	style := styles.fail
	if kind == kittui.NoticeWarning {
		style = styles.warning
	}
	n, err := kittui.NewNotice(kittui.NoticeSpec{ID: "note", Kind: kind, Title: text})
	if m.height < noticeMinHeight || err != nil {
		return "\n\n" + m.wrapped(style, text)
	}
	lines, _ := n.Rows(styles.Styles, m.usable(0), false)
	return "\n" + strings.Join(lines, "\n")
}
