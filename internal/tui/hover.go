package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// hoverState is the highlight under the pointer and the screen it is laid over. A motion without a button only
// moves it, so the view then highlights the screen drawn last instead of drawing anew.
type hoverState struct {
	mark     kittui.Hover
	finished string
	bare     bool
}

// view is the screen to show: the one drawn last where only the pointer moved since, else a new one.
func (m *Model) view() string {
	if m.hover.bare && m.drawn {
		return shown(m.highlighted(m.hover.finished))
	}
	return m.render()
}

// highlighted lays the highlight for the frame drawn last over its finished screen.
func (m *Model) highlighted(view string) string {
	targets := m.shownTargets
	if m.menu == nil && m.modal == nil {
		targets = m.uncoveredTargets
	}
	found, _ := targets()
	enabled := m.mouseEnabled() && !m.tooSmall && !m.keyCapture()
	frame := kittui.NewMouseMap(slices.Concat(found, m.toastTargets), enabled, nil)
	return m.hover.mark.Draw(styles.Styles, view, frame)
}

// uncoveredTargets are the targets of the screen without what a dialog takes a click for and does nothing with:
// its blank ground and the tabs under it. Neither is highlighted.
func (m *Model) uncoveredTargets() ([]kittui.Target, []func() tea.Cmd) {
	d := m.dialogBox
	if d.x1 <= d.x0 || d.y1 <= d.y0 {
		return m.mouseTargets()
	}
	tabs := m.frameTabs
	m.dialogBox = hit{}
	m.frameTabs = slices.DeleteFunc(slices.Clone(tabs), func(t kittui.Target) bool {
		r := t.Rect
		return r.X < d.x1 && r.X+r.Width > d.x0 && r.Y < d.y1 && r.Y+r.Height > d.y0
	})
	defer func() { m.dialogBox, m.frameTabs = d, tabs }()
	return m.mouseTargets()
}

// movePointer notes where the event leaves the pointer. It reports a motion without a button, which is for the
// highlight alone: it is no activity, clears nothing and reaches nothing else.
func (m *Model) movePointer(frame *kittui.MouseMap, msg tea.MouseMsg) bool {
	bare, _ := m.hover.mark.Move(frame, msg)
	m.hover.bare = bare
	return bare
}
