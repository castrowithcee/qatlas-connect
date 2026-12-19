package tui

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// helpOf is the help open over the screen, nil for none.
func helpOf(m *Model) *kittui.Help {
	h, _ := m.modal.(*kittui.Help)
	return h
}

func helpOpen(m *Model) bool { return helpOf(m) != nil }

var helpPosition = regexp.MustCompile(`lines (\d+)-(\d+) of (\d+)`)

// helpScroll is the first shown line of the help text, counted from 0, and whether its last line is in view,
// as the position line of the drawn help says; a text without that line fits.
func helpScroll(t *testing.T, m *Model) (offset int, atEnd bool) {
	t.Helper()
	found := helpPosition.FindAllStringSubmatch(ansi.Strip(m.render()), -1)
	if len(found) == 0 {
		return 0, true
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	last := found[len(found)-1]
	return n(last[1]) - 1, n(last[2]) == n(last[3])
}

func helpOffset(t *testing.T, m *Model) int {
	t.Helper()
	offset, _ := helpScroll(t, m)
	return offset
}

// ? opens the help on the page of the screen from the tab line and from the list, the pages turn with the arrow
// keys, and esc returns to where it was opened.
func TestHelpShowsThePageOfTheScreenAndClosesWithEscape(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	// The Library has pages of its own, so the walk starts on the Overview, whose page is the first one.
	m.section, m.screen = sectionOverview, screenNav
	if keys := strings.Join(strings.Fields(screenOf(m)), " "); !strings.Contains(keys, ": cmds") || !namesHelp(keys) {
		t.Errorf("the tab line keys do not offer ? help:\n%s", screenOf(m))
	}

	press(t, m, "?")
	if !helpOpen(m) || m.screen != screenNav {
		t.Fatalf("? on the tab line: help %v over screen %v", helpOpen(m), m.screen)
	}
	if topic, page := helpOf(m).Page(); topic != "start" || page != "index" {
		t.Errorf("the Overview opened the page %s/%s, want start/index", topic, page)
	}
	view := m.render()
	if !strings.Contains(view, "Welcome to Qatlas Connect") || !strings.Contains(view, " Help ") {
		t.Errorf("the page of the Overview is not shown:\n%s", view)
	}
	press(t, m, "right")
	if topic, page := helpOf(m).Page(); topic != "start" || page != "overview" {
		t.Errorf("right shows %s/%s, want start/overview", topic, page)
	}
	press(t, m, "left")
	if topic, page := helpOf(m).Page(); topic != "start" || page != "index" {
		t.Errorf("left shows %s/%s, want the page before", topic, page)
	}
	press(t, m, "esc")
	if helpOpen(m) || m.screen != screenNav {
		t.Fatalf("esc returned to screen %v, help open %v, want the tab line", m.screen, helpOpen(m))
	}
}

// ? offers itself in the footer of the list and opens the help there, and esc returns to the list.
func TestHelpOpensFromTheListAndEscReturns(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	press(t, m, "enter")
	if keys := strings.Join(strings.Fields(screenOf(m)), " "); !strings.Contains(keys, ": cmds") || !namesHelp(keys) {
		t.Errorf("the list keys do not offer ? help:\n%s", screenOf(m))
	}
	press(t, m, "?")
	if !helpOpen(m) {
		t.Fatalf("? in the list does not open the help:\n%s", screenOf(m))
	}
	press(t, m, "esc")
	if helpOpen(m) || m.screen != screenList {
		t.Errorf("esc returned to screen %v, want the list", m.screen)
	}
}

// A screen without a page of its own shows the first page, and the search and the table of contents of the
// pages open and close inside the help.
func TestHelpHasASearchAndAContentsList(t *testing.T) {
	m, _, _ := newModel(t)
	// High enough for the contents of every topic at once.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 110})
	press(t, m, "?", "o")
	view := m.render()
	for _, want := range []string{"Welcome", "Dialogs and lists", "Delete", "Quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("the contents lack %q:\n%s", want, view)
		}
	}
	press(t, m, "esc", "/")
	typeText(t, m, "unsaved")
	if view := m.render(); !strings.Contains(view, "Unsaved changes") {
		t.Errorf("the search finds no page for %q:\n%s", "unsaved", view)
	}
	press(t, m, "enter")
	if topic, page := helpOf(m).Page(); topic != "common" || page != "leave" {
		t.Errorf("enter on a hit opened %s/%s, want common/leave", topic, page)
	}
	press(t, m, "esc")
	if helpOpen(m) {
		t.Error("esc did not close the help")
	}
}

// The help follows the language of the editor.
func TestHelpPagesFollowTheLanguageOfTheEditor(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m.section, m.screen = sectionOverview, screenNav
	lang := uiLang
	t.Cleanup(func() { uiLang = lang })
	uiLang = i18n.German
	press(t, m, "?")
	if view := m.render(); !strings.Contains(view, "Willkommen bei Qatlas Connect") {
		t.Errorf("the page is not German:\n%s", view)
	}
}

// A page longer than its room scrolls, over the screen and in the workspace, and the screen keeps its size
// while it does.
func TestHelpScrollsWithinItsRoom(t *testing.T) {
	m, _, _ := newModel(t)
	for _, size := range []struct{ width, height int }{{100, 28}, {60, 24}, {40, minimumHeight}} {
		m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		m.screen = screenNav
		press(t, m, "?")
		view := m.render()
		assertViewFits(t, view, size.width, size.height)
		if !strings.Contains(view, "lines 1-") {
			t.Fatalf("%dx%d: the page does not say it scrolls:\n%s", size.width, size.height, view)
		}
		press(t, m, "down", "down")
		if got := helpOffset(t, m); got != 2 {
			t.Errorf("%dx%d: down twice scrolled to %d", size.width, size.height, got)
		}
		press(t, m, "end")
		assertViewFits(t, m.render(), size.width, size.height)
		end, atEnd := helpScroll(t, m)
		if !atEnd {
			t.Errorf("%dx%d: end does not show the last line:\n%s", size.width, size.height, m.render())
		}
		press(t, m, "down")
		if got := helpOffset(t, m); got != end {
			t.Errorf("%dx%d: down scrolled past the end", size.width, size.height)
		}
		press(t, m, "home")
		if got := helpOffset(t, m); got != 0 {
			t.Errorf("%dx%d: home scrolled to %d", size.width, size.height, got)
		}
		press(t, m, "pgdown")
		if helpOffset(t, m) == 0 {
			t.Errorf("%dx%d: pgdown did not scroll", size.width, size.height)
		}
		press(t, m, "right")
		if got := helpOffset(t, m); got != 0 {
			t.Errorf("%dx%d: a new page does not start at its top", size.width, size.height)
		}
		press(t, m, "esc")
	}
}

// Where keys are text, ? is text: in a form and in the filter of a list.
func TestQuestionMarkIsTextWhereTextIsTyped(t *testing.T) {
	m, _, _ := newModel(t)
	press(t, m, "2", "n")
	typeText(t, m, "a?b")
	if m.screen != screenForm || m.fieldValue("name") != "a?b" {
		t.Errorf("? in a form left it or was not typed: screen %v name %q", m.screen, m.fieldValue("name"))
	}

	list, _, _ := newModel(t)
	// The search field of a list with a filter bar stands in the bar, which a list without entries has not.
	seedServices(t, list, "a-one")
	press(t, list, "enter", "/", "?")
	if list.screen != screenList || list.list.Query() != "?" {
		t.Errorf("? in a filter was not typed: screen %v query %q", list.screen, list.list.Query())
	}
}

// The help stands as a framed panel over the screen it was opened from wherever three text rows and an inner
// width of 36 cells fit, and fills the workspace below that; the topics are tabs and the keys are named, also
// without colour, and every size from 44x15 up draws it without error.
func TestHelpIsAPanelOverTheScreenWhereThereIsRoom(t *testing.T) {
	type size struct {
		width, height int
		over          bool
	}
	sizes := []size{{100, 28, true}, {60, 20, true}, {59, 20, true},
		{43, minimumHeight, false}, {minimumWidth, minimumHeight, false}}
	for w := 44; w <= 59; w++ {
		for h := minimumHeight; h <= 19; h++ {
			sizes = append(sizes, size{w, h, true})
		}
	}
	for _, noColor := range []bool{false, true} {
		restoreRenderer(t)
		t.Setenv("NO_COLOR", "")
		useDarkColours()
		if noColor {
			withNoColor(t)
		}
		m, _, _ := newModel(t)
		for _, size := range sizes {
			m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
			m.screen = screenNav
			m.section = sectionOverview
			press(t, m, "?")
			if m.fail != "" {
				t.Fatalf("%dx%d: the help failed: %s", size.width, size.height, m.fail)
			}
			view := m.render()
			assertViewFits(t, view, size.width, size.height)
			plain := ansi.Strip(view)
			framed := strings.Contains(plain, "╭─ Help ") || strings.Contains(plain, "╔═ Help ")
			if framed != size.over {
				t.Errorf("%dx%d: panel over the screen = %v:\n%s", size.width, size.height, framed, plain)
			}
			if !strings.Contains(plain, "Welcome") || !strings.Contains(plain, "close") {
				t.Errorf("%dx%d: the help lacks its page or its keys:\n%s", size.width, size.height, plain)
			}
			if noColor && plain != view {
				t.Errorf("%dx%d: NO_COLOR still emits escape sequences", size.width, size.height)
			}
			press(t, m, "esc")
			if helpOpen(m) {
				t.Fatalf("%dx%d: esc left the help open", size.width, size.height)
			}
		}
	}
}

// The help opens on the page of the screen every time, not on the page it showed last.
func TestHelpOpensOnThePageOfTheScreen(t *testing.T) {
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 42})
	m.section, m.screen = sectionOverview, screenNav
	press(t, m, "?", "right", "right", "esc", "?")
	if topic, page := helpOf(m).Page(); topic != "start" || page != "index" {
		t.Fatalf("the help opens on %s/%s, want the page of the Overview", topic, page)
	}
}
