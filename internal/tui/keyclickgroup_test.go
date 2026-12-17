package tui

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// clickBindings are the key bindings the click test runs every navigation form with: the default one and one
// that rebinds some keys.
var clickBindings = []struct {
	name string
	keys map[action]string
}{
	{"default keys", nil},
	{"rebound keys", map[action]string{actInfo: "f3", actSave: "f7", actHelp: "ctrl+x", actCommand: "f6", actLock: "ctrl+l"}},
}

// clickCounts sums what the screens of the click test drew, so the test can tell that no kind of control went
// untested.
type clickCounts struct {
	backButtons, footerTargets atomic.Int32
	mu                         sync.Mutex
	lists                      listTargetCount
	bars                       barTargetCount
}

func (c *clickCounts) add(lists listTargetCount, bars barTargetCount) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lists.add(lists)
	c.bars.add(bars)
}

func (c *clickCounts) check(t *testing.T) {
	t.Helper()
	if c.backButtons.Load() == 0 || c.footerTargets.Load() == 0 {
		t.Fatalf("back buttons %d, footer targets %d: the screens drew no such control", c.backButtons.Load(), c.footerTargets.Load())
	}
	if !c.lists.complete() {
		t.Fatalf("list targets %+v: the lists drew no such target", c.lists)
	}
	if !c.bars.complete() {
		t.Fatalf("filter bar targets %+v: the bars drew no such target", c.bars)
	}
}

// complete reports whether every kind of list target was drawn.
func (c listTargetCount) complete() bool {
	return c.rows > 0 && c.groups > 0 && c.search > 0 && c.free > 0 && c.ticks > 0 && c.all > 0
}

// complete reports whether every kind of filter bar target was drawn.
func (c barTargetCount) complete() bool {
	return c.fields > 0 && c.values > 0 && c.button > 0 && c.modalFields > 0 && c.modalValues > 0 &&
		c.search > 0 && c.free > 0 && c.keys > 0
}

// wheelNotches are the checks that a notch of the wheel acts as keys. A notch sets the process-wide
// wheelClamp, so no other test may run while one is turned: the parallel tests only queue theirs.
type wheelNotches struct {
	mu      sync.Mutex
	notches []wheelNotch
}

type wheelNotch struct {
	what  string
	build func(t *testing.T) *Model
	x, y  int
	keys  []string
}

// add queues the check that a notch down at (x, y) of a model from build acts as keys.
func (w *wheelNotches) add(what string, build func(t *testing.T) *Model, x, y int, keys ...string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.notches = append(w.notches, wheelNotch{what, build, x, y, keys})
}

// run turns the queued notches one after the other.
func (w *wheelNotches) run(t *testing.T) {
	t.Helper()
	for _, n := range w.notches {
		pressed, wheeled := n.build(t), n.build(t)
		press(t, pressed, n.keys...)
		wheelEvent(t, wheeled, n.x, n.y, tea.MouseWheelDown)
		if want, got := clickState(pressed), clickState(wheeled); want != got {
			t.Errorf("%s: a notch of the wheel does not act as the keys %q:\nkey:\n%s\nwheel:\n%s", n.what, n.keys, want, got)
		}
	}
}

// clickGroup runs the click tests of one navigation form under the keys bound at the moment.
type clickGroup struct {
	form   string
	counts *clickCounts
	wheels wheelNotches
}

// inForm gives every model of build the navigation form of the group.
func (g *clickGroup) inForm(build func(t *testing.T) *Model) func(t *testing.T) *Model {
	return func(t *testing.T) *Model {
		m := build(t)
		m.prefs.Navigation = g.form
		return m
	}
}

// inDefault reports whether the group has the default form, the only one where a popup covers the frame.
func (g *clickGroup) inDefault() bool { return g.form == PrefsSchema().DefaultNavigation }

// run starts a parallel test of the group.
func (g *clickGroup) run(t *testing.T, name string, test func(t *testing.T)) {
	t.Run(name, func(t *testing.T) {
		t.Parallel()
		test(t)
	})
}

// screens tests the targets of the frame of every screen.
func (g *clickGroup) screens(t *testing.T) {
	for _, screen := range keyLineScreens() {
		build := g.inForm(screen.build)
		g.run(t, screen.name, func(t *testing.T) {
			base := build(t)
			base.render()
			bars := assertBarTargetsClickAsKeys(t, base, build)
			g.counts.add(listTargetCount{}, bars)
			if base.modalShown() {
				if len(base.frameKeys) > 0 {
					t.Fatalf("the frame behind a modal has key targets: %+v", base.frameKeys)
				}
				return
			}
			assertFrameControlsAreTargets(t, base)
			for _, target := range base.frameKeys {
				x, y := target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y
				if target.Action == actBack && y == 0 {
					g.counts.backButtons.Add(1)
				}
				if y > 0 {
					g.counts.footerTargets.Add(1)
				}
				assertClickActsAsKey(t, build, x, y, firstKey(t, target.Action))
			}
			assertFormTargetsClickAsKeys(t, base, build, &g.wheels)
			lists := assertListTargetsClickAsKeys(t, base, build)
			lists.add(assertWorkListTargetsClickAsKeys(t, base, build))
			g.counts.add(lists, barTargetCount{})
			if base.screen == screenNav && !base.onOptionBar() {
				assertTabTargetsClickAsKeys(t, base, build)
			}
		})
	}
}

// assertTabTargetsClickAsKeys requires the tabs and the path of the navigation to act as the keys that reach
// them. On the focused tab line the arrows reach a tab as its click does: the area opens there and the line
// keeps the focus; the sub-tabs lie one line down. On the path left and right choose its section and enter
// opens it, as on the choice field.
func assertTabTargetsClickAsKeys(t *testing.T, base *Model, build func(t *testing.T) *Model) {
	t.Helper()
	active := base.section.area()
	for _, target := range base.frameTabs {
		if target.Item == kittui.ItemTabsMore {
			continue
		}
		a, _ := areaByName(string(target.Area))
		keys := slices.Repeat([]string{"right"}, (int(a)-int(active)+int(areaCount))%int(areaCount))
		switch {
		case target.Zone == kittui.ZonePath && target.Tab == "":
			keys = []string{"left", "enter"}
		case target.Zone == kittui.ZonePath:
			keys = []string{"right", "enter"}
		case target.Zone == kittui.ZoneTabs && base.navForm() == kittui.NavHeaderChoice:
			keys = []string{"enter"}
		case target.Tab != "":
			at := slices.IndexFunc(areaSections[a], func(s section) bool { return s.key() == string(target.Tab) })
			keys = append([]string{"down"}, slices.Repeat([]string{"right"}, at-base.section.index())...)
		}
		assertClickActsAsKey(t, build, target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y, keys...)
	}
}

// overlays tests the help, the explanation, the command line, the pickers and the lists that are screens of
// their own, which turn the wheel.
func (g *clickGroup) overlays(t *testing.T) {
	for _, help := range clickHelps() {
		build := func(t *testing.T) *Model {
			m := help.build(t)
			m.prefs.Navigation = g.form
			// The targets of the open help come from the last drawing, which the form changes.
			m.render()
			return m
		}
		g.run(t, help.name, func(t *testing.T) { assertHelpTargetsClickAsKeys(t, build, help.lists, &g.wheels) })
	}
	// The command line stands over the screen in the default form, where it covers the frame, and falls back
	// to the workspace in every form.
	lines := [][2]int{{43, 30}}
	if g.inDefault() {
		lines = append(lines, [2]int{140, 40})
	}
	for _, size := range lines {
		g.run(t, fmt.Sprintf("command line %dx%d", size[0], size[1]), func(t *testing.T) {
			assertCommandLineTargetsClickAsKeys(t, g.form, size[0], size[1], &g.wheels)
		})
	}
	if g.inDefault() {
		g.run(t, "explanation", func(t *testing.T) { assertExplanationTargetsClickAsKeys(t, &g.wheels) })
	}
	// Over the screen the picker hides the frame of the form, so it stands there in the default form alone;
	// in the workspace it stands under the frame of every form.
	for _, size := range [][2]int{{100, 40}, {minimumWidth, minimumHeight}} {
		if size[0] > minimumWidth && !g.inDefault() {
			continue
		}
		g.run(t, fmt.Sprintf("value picker %dx%d", size[0], size[1]), func(t *testing.T) {
			assertPickerTargetsClickAsKeys(t, g.form, size[0], size[1], &g.wheels)
		})
	}
	// The tool picker stands over the form and hides its frame, so it is tested in the default form.
	if g.inDefault() {
		g.run(t, "tool picker", func(t *testing.T) { assertToolPickerTargetsClickAsKeys(t, &g.wheels) })
	}
	g.lists(t)
}

// lists tests the path list and the lists that are screens of their own; the lists over the screen stand
// there in the default form alone.
func (g *clickGroup) lists(t *testing.T) {
	for _, size := range [][2]int{{100, 40}, {minimumWidth, minimumHeight}} {
		g.run(t, fmt.Sprintf("path list %dx%d", size[0], size[1]), func(t *testing.T) {
			assertPathTargetsClickAsKeys(t, g.form, size[0], size[1], &g.wheels)
		})
	}
	for _, list := range choiceLists() {
		for _, size := range [][2]int{{100, 40}, {minimumWidth, minimumHeight}} {
			if size[0] > minimumWidth && !g.inDefault() {
				continue
			}
			g.run(t, fmt.Sprintf("%s %dx%d", list.name, size[0], size[1]), func(t *testing.T) {
				assertChoiceTargetsClickAsKeys(t, list.open, list.screen, list.search, g.form, size[0], size[1], &g.wheels)
			})
		}
	}
}

// logs tests the date forms, rows, details and filter bars of the Logs. A popup covers the frame, so it is
// tested in the default form; the bar and the workspace stand below the frame of every form.
func (g *clickGroup) logs(t *testing.T) {
	for _, date := range clickLogDates(g.form) {
		if date.popup && !g.inDefault() {
			continue
		}
		g.run(t, date.name, func(t *testing.T) { assertLogDateTargetsClickAsKeys(t, date.build, date.calendar) })
	}
	for _, rows := range clickLogRows(g.form) {
		g.run(t, rows.name, func(t *testing.T) { assertLogRowTargetsClickAsKeys(t, rows.build) })
	}
	for _, detail := range clickLogDetails(g.form) {
		g.run(t, detail.name, func(t *testing.T) { assertLogDetailTargetsClickAsKeys(t, detail.build, detail.want) })
	}
	for _, bar := range clickLogBars(g.form) {
		if bar.popup && !g.inDefault() {
			continue
		}
		g.run(t, bar.name, func(t *testing.T) { assertLogBarTargetsClickAsKeys(t, bar.build) })
	}
}

// dialogs tests the questions and the input dialogs.
func (g *clickGroup) dialogs(t *testing.T) {
	for _, dialog := range clickDialogs() {
		build := g.inForm(dialog.build)
		g.run(t, dialog.name, func(t *testing.T) { assertDialogTargetsClickAsKeys(t, build) })
	}
	for _, dialog := range clickInputDialogs() {
		// An input dialog over the screen covers the frame of the form; in the workspace it stands under it.
		if !g.inDefault() && !strings.HasSuffix(dialog.name, " in the workspace") {
			continue
		}
		build := g.inForm(dialog.build)
		g.run(t, dialog.name, func(t *testing.T) { assertDialogTargetsClickAsKeys(t, build) })
	}
}

// pasteServiceForm opens a new service form like startServiceForm, but hands each value over as one paste.
// Every key press redraws the screen to check its size, and the click test builds each model twice per
// target, so typing the values rune by rune made up most of its time.
func pasteServiceForm(t *testing.T) (*Model, string) {
	t.Helper()
	m, _, path := newModel(t)
	openSectionByName(t, m, sectionServices)
	pressNew(t, m)
	m.Update(tea.PasteMsg{Content: "wiki"})
	press(t, m, "tab", "tab")
	m.Update(tea.PasteMsg{Content: "https://wiki.example.invalid"})
	return m, path
}
