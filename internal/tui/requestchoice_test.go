package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

func requestUntil(span time.Duration) string { return config.FormatActiveUntil(requestEpoch.Add(span)) }

// chooseTemporary opens the choice of the request shown and moves to the limited time, the last way.
func (w *requestWorld) chooseTemporary() {
	w.t.Helper()
	press(w.t, w.m, "y")
	if w.m.requestChoice == nil {
		w.t.Fatalf("no choice, status %q, fail %q", w.m.said(), w.m.fail)
	}
	press(w.t, w.m, slices.Repeat([]string{"down"}, len(w.m.requestChoice.modes)-1)...)
	press(w.t, w.m, "enter")
	if _, open := w.m.modal.(*durationModal); !open {
		w.t.Fatalf("no durations, modal %T", w.m.modal)
	}
}

func (w *requestWorld) wantView(wants ...string) {
	w.t.Helper()
	view := flatText(w.m.render())
	for _, want := range wants {
		if !strings.Contains(view, want) {
			w.t.Errorf("the view lacks %q:\n%s", want, view)
		}
	}
}

// clickKey clicks the key of act in the footer.
func (w *requestWorld) clickKey(act action) {
	w.t.Helper()
	w.m.render()
	for _, target := range w.m.frameKeys {
		if target.Action == act {
			clickAt(w.t, w.m, target.Rect.X+(target.Rect.Width-1)/2, target.Rect.Y)
			return
		}
	}
	w.t.Fatalf("the footer has no target for %v", act)
}

// Accepting for a limited time asks for the duration, names the end, and changes neither effects nor tools list.
func TestRequestAcceptForALimitedTime(t *testing.T) {
	for _, conn := range []string{"listed", "reader"} {
		w := newRequestWorld(t, "none")
		w.ask(conn, "", "wiki.admin.reset", "wiki.pages.update")
		before := w.config().Connections[conn]
		w.onRequest()
		w.chooseTemporary()
		takeDuration(t, w.m, "30m")
		w.wantView("offers these tools for 30m", "wiki.admin.reset", "wiki.pages.update", "Every other tool stays as it is")
		if got := w.config().Connections[conn]; len(got.TemporaryTools) != 0 {
			t.Fatalf("%s: saved before it was confirmed: %+v", conn, got)
		}
		pump(t, w.m, "enter")
		got := w.config().Connections[conn]
		want := []config.TemporaryTool{{Tool: "wiki.admin.reset", Until: requestUntil(30 * time.Minute)},
			{Tool: "wiki.pages.update", Until: requestUntil(30 * time.Minute)}}
		if !slices.Equal(got.TemporaryTools, want) || !slices.Equal(got.Effects, before.Effects) || !slices.Equal(got.Tools, before.Tools) {
			t.Errorf("%s: connection = %+v", conn, got)
		}
		if w.m.screen != screenList || !strings.Contains(w.m.said(), "Accepted 2 tool(s) for "+conn+", until ") || len(w.openRequests()) != 0 {
			t.Errorf("%s: screen %v, status %q, fail %q", conn, w.m.screen, w.m.said(), w.m.fail)
		}
	}
}

func TestRequestAcceptForACustomDurationAndBack(t *testing.T) {
	w := newRequestWorld(t, "none")
	w.ask("reader", "", "wiki.pages.update")
	w.onRequest()
	w.chooseTemporary()
	// Leaving the durations returns to the choice, leaving that to the request.
	press(t, w.m, "esc")
	if w.m.modal != nil || w.m.requestChoice == nil {
		t.Fatalf("after esc: modal %T, choice %v", w.m.modal, w.m.requestChoice)
	}
	press(t, w.m, "enter")
	takeDuration(t, w.m, "custom duration")
	if ids := w.m.helpScreens(); !slices.Contains(ids, dialogHelp(tLimitCustomTitle)) {
		t.Errorf("help of the duration = %v", ids)
	}
	typeText(t, w.m, "soon")
	press(t, w.m, "enter")
	if w.m.modal == nil || w.m.requestChoice.limit != "" {
		t.Fatal("a duration that does not read was taken")
	}
	press(t, w.m, slices.Repeat([]string{"backspace"}, len("soon"))...)
	typeText(t, w.m, "2h30m")
	press(t, w.m, "enter")
	w.wantView("offers these tools for 2h30m")
	press(t, w.m, "esc")
	w.wantView("Add the effects", "Switch to a tools list", "For a limited time")
	press(t, w.m, "enter")
	takeDuration(t, w.m, "4h")
	pump(t, w.m, "y")
	want := []config.TemporaryTool{{Tool: "wiki.pages.update", Until: requestUntil(4 * time.Hour)}}
	if got := w.config().Connections["reader"].TemporaryTools; !slices.Equal(got, want) {
		t.Errorf("temporary tools = %v, want %v", got, want)
	}
}

// Every step takes the mouse: the keys of the footer and the durations.
func TestRequestAcceptForALimitedTimeByClick(t *testing.T) {
	w := newRequestWorld(t, "none")
	w.ask("listed", "", "wiki.pages.update")
	w.onRequest()
	w.clickKey(actYes)
	press(t, w.m, "down")
	w.clickKey(actEnter)
	w.m.render()
	clickOn(t, w.m, "15m")
	if w.m.requestChoice.limit == "" {
		doubleClick(t, func() { clickOn(t, w.m, "15m") })
	}
	if w.m.requestChoice.limit != "15m" {
		t.Fatalf("limit = %q", w.m.requestChoice.limit)
	}
}

// withPurgeTool adds a tool below wiki.pages.* that needs its exact ID.
func withPurgeTool(t *testing.T) {
	was := requestProvider.Tools
	requestProvider.Tools = append(slices.Clone(was),
		config.ToolMetadata{ID: "wiki.pages.purge", Effect: config.EffectDelete, RequiresToolAllowList: true, Group: "pages"})
	t.Cleanup(func() { requestProvider.Tools = was })
}

// A sensitive tool below a requested prefix is not offered with it, and the choice and the confirmation say so.
func TestRequestAcceptNamesWhatAPrefixLeavesOut(t *testing.T) {
	const note = "Not included: wiki.pages.purge"
	withPurgeTool(t)
	w := newRequestWorld(t, "none")
	w.ask("reader", "", "wiki.pages.*")
	w.onRequest()
	press(t, w.m, "y")
	w.wantView(note)
	press(t, w.m, "esc")
	w.chooseTemporary()
	takeDuration(t, w.m, "10m")
	w.wantView("wiki.pages.*", note)
}

// The confirmation says whether the change is approved, and an entry that came into the file by hand is not
// approved along with it.
func TestRequestAcceptForALimitedTimeApprovesOnlyItsOwnChange(t *testing.T) {
	for _, byHand := range []bool{false, true} {
		w := newRequestWorld(t, "unlocked")
		w.approveVaulted()
		w.ask("vaulted", "", "wiki.pages.delete")
		w.onRequest()
		w.chooseTemporary()
		takeDuration(t, w.m, "1h")
		w.wantView("The change is approved in the same step.")
		if byHand {
			cfg := w.config()
			conn := cfg.Connections["vaulted"]
			conn.TemporaryTools = []config.TemporaryTool{{Tool: "wiki.admin.reset", Until: requestUntil(24 * time.Hour)}}
			cfg.Connections["vaulted"] = conn
			mustNoError(t, w.store.Save(cfg))
		}
		pump(t, w.m, "enter")
		if w.m.screen == screenAdminAuth {
			typeText(t, w.m, requestPassphrase)
			pump(t, w.m, "enter")
		}
		if got := w.stillOpen("vaulted"); got != byHand {
			t.Errorf("by hand %v: open = %v, status %q", byHand, got, w.m.said())
		}
		if byHand && !strings.Contains(w.m.said(), "was already open") {
			t.Errorf("status = %q", w.m.said())
		}
	}
}

// Removing a tool offered for a limited time ends that and keeps a connection by effect as it is.
func TestRequestRemoveEndsALimitedTime(t *testing.T) {
	w := newRequestWorld(t, "none")
	cfg := w.config()
	conn := cfg.Connections["reader"]
	conn.TemporaryTools = []config.TemporaryTool{{Tool: "wiki.pages.update", Until: requestUntil(time.Hour)}}
	cfg.Connections["reader"] = conn
	mustNoError(t, w.store.Save(cfg))
	w.askRemove("reader", "", "wiki.pages.update")
	w.onRequest()
	press(t, w.m, "y")
	if view := flatText(w.m.render()); strings.Contains(view, "tools list") || !strings.Contains(view, "Offers 2 tools afterwards.") {
		t.Errorf("the confirmation:\n%s", view)
	}
	pump(t, w.m, "enter")
	if got := w.config().Connections["reader"]; len(got.TemporaryTools) != 0 || !slices.Equal(got.Effects, []config.Effect{config.EffectRead}) {
		t.Errorf("connection = %+v, fail %q", got, w.m.fail)
	}
}

// The choice and the confirmation with every note they can have fit 80 columns, down to the last line.
func TestRequestChoiceFitsASmallTerminalInBothLanguages(t *testing.T) {
	withPurgeTool(t)
	for lang, last := range map[i18n.Lang]string{i18n.English: "review it there.", i18n.German: "prüfe sie dort."} {
		w := newRequestWorld(t, "unlocked")
		w.ask("vaulted", "", "wiki.pages.*", "wiki.pages.delete", "wiki.pages.update", "wiki.spaces.create")
		useLanguage(t, lang)
		w.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		w.onRequest()
		press(t, w.m, "y")
		for range 3 {
			w.wantView("wiki.pages.purge", last)
			assertViewFits(t, w.m.render(), 80, 24)
			press(t, w.m, "down")
		}
		w.m.requestChoice.cursor, w.m.requestChoice.limit = 2, "30m"
		w.wantView("wiki.pages.*", "wiki.pages.delete", "wiki.pages.purge", last)
		assertViewFits(t, w.m.render(), 80, 24)
	}
}
