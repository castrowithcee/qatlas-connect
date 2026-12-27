package tui

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	kit "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/charmbracelet/x/ansi"

	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// rebind gives an action another default key for one test: the table is checked again by the kit, so the key
// must be one a table may hold.
func rebind(t *testing.T, a action, key string) {
	t.Helper()
	keepKeys(t)
	table := make([]kit.Action, len(keyTable))
	for i, e := range keyTable {
		if e.ID == a {
			e.DefaultKeys = []string{key}
		}
		table[i] = e
	}
	km, err := newKeymap(table)
	if err != nil {
		t.Fatalf("rebind %s to %q: %v", a, key, err)
	}
	keyTable, keymap = table, km
}

func TestDefaultKeymapKeepsTheKnownKeys(t *testing.T) {
	want := map[action]string{
		actInfo: "i", actSave: "ctrl+s", actHelp: "?", actCommand: ":", actLock: "ctrl+l", actBack: "esc", actDelete: "delete",
		actForceQuit: "ctrl+c", actUp: "up", actDown: "down", actLeft: "left", actRight: "right", actHome: "home",
		actEnd: "end", actPageUp: "pgup", actPageDown: "pgdown", actNext: "tab", actPrev: "shift+tab",
		actActions: "k", actActionsF4: "f4",
		actTopicNext: "tab", actTopicPrev: "shift+tab", actOutline: "o",
		actEnter: "enter", actSpace: "space", actSearch: "/", actQuit: "q", actYes: "y", actNo: "n", actDiscard: "d",
		actSetup: "g", actCopy: "c", actNew: "n", actApproveAll: "Y", actEdit: "e", actRename: "f2", actReveal: "V",
		actSummary: "s", actFilter: "f", actRevert: "B", actSessions: "M", actLogs: "l", actClone: "C",
		actTest: "t", actUpdate: "U", actWrite: "W", actDecline: "x", actBlock: "b", actTickAll: "a",
		actRemoveField: "f8", actSuggestPrev: "ctrl+p", actSuggestNext: "ctrl+n", actNextKind: "f6",
		actReload: "R", actArea: "1", actMenu: "m", action(kit.ActionHelpF9): "f9",
		kit.ActionLogWrap: "w", kit.ActionLogNextMatch: "]", kit.ActionLogPrevMatch: "[", kit.ActionTextNumbers: "#",
	}
	if len(keyTable) != len(want) {
		t.Fatalf("keymap has %d actions, want %d", len(keyTable), len(want))
	}
	for a, key := range want {
		if tableKey(a) != key {
			t.Errorf("action %q is bound to %q, want %q", a, tableKey(a), key)
		}
	}
	if !keyIs(tea.KeyPressMsg{Code: 'i', Text: "i"}, actInfo) || keyIs(tea.KeyPressMsg{}, actInfo) {
		t.Error("the info action does not match exactly its key")
	}
	if keyLabel(actSave) != "ctrl+s" || keyLabel(actHelp) != "?" {
		t.Errorf("labels = %q, %q", keyLabel(actSave), keyLabel(actHelp))
	}
}

func TestRebindingChangesFooterAndDispatchTogether(t *testing.T) {
	rebind(t, actHelp, "ctrl+x")
	rebind(t, actCommand, "f3")
	rebind(t, actSave, "f7")
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	press(t, m, "k")
	if view := flatText(m.render()); !strings.Contains(view, "F3 ") || !strings.Contains(view, "ctrl+x/F9 ") || strings.Contains(view, " ?/F9") {
		t.Fatalf("the action overview does not follow the keymap:\n%s", view)
	}
	press(t, m, "esc")
	press(t, m, "?")
	if helpOpen(m) {
		t.Fatal("the old help key still opens the help")
	}
	press(t, m, ":")
	if cmdlineOpen(m) {
		t.Fatal("the old command key still opens the command line")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF3})
	if !cmdlineOpen(m) {
		t.Fatalf("the new command key left screen %v", m.screen)
	}
	press(t, m, "esc")
	m.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if !helpOpen(m) {
		t.Fatalf("the new help key left screen %v", m.screen)
	}
	if !strings.Contains(m.render(), "esc/ctrl+x close") {
		t.Errorf("the help footer does not follow the keymap:\n%s", m.render())
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if helpOpen(m) {
		t.Fatal("the new help key does not close the help")
	}

	press(t, m, "2", "n")
	for _, old := range []string{"f2", "ctrl+s"} {
		press(t, m, old)
	}
	if m.fail != "" || m.said() != "" {
		t.Fatalf("the old save key still saves: fail %q status %q", m.fail, m.said())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF7})
	if m.fail == "" && m.said() == "" {
		t.Fatal("the new save key does nothing")
	}
}

// Every key a footer names for a global action comes from the keymap: no screen file spells one as a
// literal in a footer text.
func TestFooterTextsNameGlobalKeysOnlyByPlaceholder(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	banned := []string{"? help", ": cmds", "ctrl+s save", "ctrl+s next", "ctrl+s write", "ctrl+s or enter", "esc back", "esc cancel", "esc close", "esc leave", "n/esc"}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "keymap.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") || !strings.Contains(line, `"`) {
				continue
			}
			for _, b := range banned {
				if strings.Contains(line, b) && strings.Contains(line, " · ") {
					t.Errorf("%s:%d spells %q in a footer text; use the key placeholder", f, i+1, b)
				}
			}
		}
	}
}

// The key table is one the kit accepts: no action without a help text in both languages, no key two actions of
// the main levels share, no key a terminal or multiplexer takes, and a binding of the preferences keeps it so.
func TestKeyTableIsValidAndRebindingKeepsItValid(t *testing.T) {
	keepKeys(t)
	if _, err := newKeymap(keyTable); err != nil {
		t.Fatal(err)
	}
	// d is the second way of delete and, in a question, discard; n is both new and, in a question, no: different levels.
	if deletes := keymap.Keys(actDelete); deletes[len(deletes)-1] != tableKey(actDiscard) || actDelete == actDiscard || tableKey(actNew) != tableKey(actNo) || actNew == actNo {
		t.Error("delete and discard, new and no should share a key on different levels")
	}
	// A swap of two keys is valid as a whole, a collision is refused as a whole.
	applyKeys(map[action]string{actInfo: "f3", actSave: "f7", actHelp: "ctrl+x", actCommand: "f13", actLock: "ctrl+]"})
	if keyLabel(actCommand) != "F13" || keyLabel(actHelp) != "ctrl+x" || keyLabel(actLock) != "ctrl+]" || keyLabel(actSave) != "F7" {
		t.Errorf("the swapped keys are not in force: %s %s %s %s", keyLabel(actCommand), keyLabel(actHelp), keyLabel(actLock), keyLabel(actSave))
	}
	applyKeys(map[action]string{actSave: "f7", actLock: "f7"})
	if keyLabel(actSave) != "ctrl+s" || keyLabel(actLock) != "ctrl+l" {
		t.Errorf("two actions on one key were taken: %s %s", keyLabel(actSave), keyLabel(actLock))
	}
}

// A key the kit reserves for a standard action is refused for any other action, in the same way the table's
// own keys are, and the keys the kit leaves free stay bindable.
func TestCheckRefusesReservedStandardKeys(t *testing.T) {
	keepKeys(t)
	refused := map[action][]string{
		actSave:    {"ctrl+l", "delete"},
		actHelp:    {"f2", ":", "ctrl+l", "ctrl+s"},
		actCommand: {"f2", "?", "ctrl+l"},
		actLock:    {"f2"},
		actInfo:    {"f2", "ctrl+l"},
	}
	for name, keys := range refused {
		for _, k := range keys {
			if _, err := keymap.CheckBinding(name, k, nil); err == nil {
				t.Errorf("Check(%s, %q) accepts a reserved standard key", name, k)
			}
		}
	}
	if _, err := keymap.CheckBinding(actInfo, "f3", nil); err != nil {
		t.Errorf("Check(info, f3) = %v", err)
	}
	// F2 was the key of save: who bound it to save keeps it.
	for _, k := range []string{"f7", "f2"} {
		if _, err := keymap.CheckBinding(actSave, k, nil); err != nil {
			t.Errorf("Check(save, %s) = %v", k, err)
		}
	}
	for _, k := range []string{"ctrl+]", "ctrl+\\"} {
		if _, err := keymap.CheckBinding(actLock, k, nil); err != nil {
			t.Errorf("Check(lock, %q) = %v", k, err)
		}
	}
}

// A file with a reserved key keeps the default of that action with a warning, and its valid keys stay.
func TestLoadKeepsValidKeysBesideAReservedOne(t *testing.T) {
	keepKeys(t)
	path := filepath.Join(t.TempDir(), kitprefs.FileName)
	if err := os.WriteFile(path, []byte("keys:\n  command: ctrl+l\n  lock: f13\n  info: f3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefs, warnings := kitprefs.Load(path, PrefsSchema())
	if len(warnings) != 1 || !strings.Contains(warnings[0], "keys.command") {
		t.Fatalf("warnings = %v", warnings)
	}
	if _, own := prefs.Keys[actCommand]; own || prefs.Keys[actLock] != "f13" || prefs.Keys[actInfo] != "f3" {
		t.Errorf("keys = %+v", prefs.Keys)
	}
	applyKeys(prefs.Keys)
	if keyLabel(actCommand) != ":" || keyLabel(actLock) != "F13" {
		t.Errorf("the loaded keys are not in force: %s %s", keyLabel(actCommand), keyLabel(actLock))
	}
	if err := os.WriteFile(path, []byte("keys:\n  info: f3\n  save: f7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if prefs, warnings = kitprefs.Load(path, PrefsSchema()); len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	applyKeys(prefs.Keys)
	if keyLabel(actSave) != "F7" {
		t.Errorf("save = %s", keyLabel(actSave))
	}
}

// Every standard action of the kit, but the menu Connect has not got, is in the table as the kit defines it.
func TestTableHoldsTheStandardActionsAsTheKitDefinesThem(t *testing.T) {
	for _, std := range kit.StandardActions() {
		if std.ID == kit.ActionMenu {
			continue
		}
		i := slices.IndexFunc(keyTable, func(a kit.Action) bool { return a.ID == std.ID })
		if i < 0 {
			t.Errorf("standard action %q is missing from the table", std.ID)
			continue
		}
		if !reflect.DeepEqual(keyTable[i], std) {
			t.Errorf("action %q = %+v, the kit defines %+v", std.ID, keyTable[i], std)
		}
	}
}

func TestEveryActionHasALevelAndHelpInBothLanguages(t *testing.T) {
	for _, d := range keyTable {
		if d.Level == "" || len(d.DefaultKeys) == 0 {
			t.Errorf("action %q has no level or key", d.ID)
		}
		if strings.HasPrefix(string(d.Help), "tui.") {
			continue // the kit's own text of a standard action
		}
		if textEN[textID(d.Help)] == "" || textDE[textID(d.Help)] == "" {
			t.Errorf("action %q lacks a help text in a language", d.ID)
		}
	}
}

// Check refuses exactly the keys the table gives to actions that cannot be replaced, whatever the other
// rules say, and accepts a free key.
func TestCheckRefusesTheKeysOfTheTable(t *testing.T) {
	keepKeys(t)
	for _, d := range keyTable {
		if d.Rebind == kit.RebindReplace {
			continue
		}
		for _, k := range d.DefaultKeys {
			for _, name := range boundActions() {
				// A table space is spelled "space", the rules know it as " ".
				if k == "space" {
					k = " "
				}
				if k == "f2" && name == actSave {
					continue // the key save had, which who bound it keeps
				}
				if k == " " && name == actInfo {
					// CheckBinding trims a space to "", which the info action takes as "no second key".
					continue
				}
				if _, err := keymap.CheckBinding(name, k, nil); err == nil {
					t.Errorf("Check(%s, %q) accepts the key of %s", name, k, d.ID)
				}
			}
		}
	}
	if _, err := keymap.CheckBinding(actHelp, "ctrl+x", nil); err != nil {
		t.Errorf("a free key is refused: %v", err)
	}
	// The table itself, not a copy of the rules, decides: a key it newly gives away is refused.
	rebind(t, actQuit, "ctrl+x")
	if _, err := keymap.CheckBinding(actHelp, "ctrl+x", nil); err == nil || !strings.Contains(err.Error(), string(actQuit)) {
		t.Errorf("Check does not consult the table: %v", err)
	}
}

// keyLiteral finds the lines that spell a key value: a case item that is a string literal, or a comparison
// of a String() with one.
var keyLiteral = regexp.MustCompile(`^\s*case\s+(?:(?:"[^"]*"|[\w.]+\([^()]*\)|[\w.]+)\s*,\s*)*"[^"]*"\s*[,:]|\.String\(\)\s*[!=]=\s*"`)

// tableKeys are the key names the keymap owns: every default key of every action. No file but keymap.go
// spells one as a key value.
func tableKeys() []string {
	var keys []string
	for _, d := range keyTable {
		for _, k := range d.DefaultKeys {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// Key values live in the keymap: no file outside it switches on a string that could be a key value.
func TestKeyLiteralsStayInTheKeymap(t *testing.T) {
	for _, f := range keyLiteralFindings(t, "*.go") {
		t.Errorf("%s", f)
	}
}

// The keys of the table have no literal anywhere: a case item or a comparison that spells one fails.
func TestTableKeysAreNeverLiterals(t *testing.T) {
	for _, f := range tableKeyFindings(t, "*.go") {
		t.Errorf("%s", f)
	}
}

// tableKeyFindings lists the lines of the files matching glob that spell a key of the table as a literal.
func tableKeyFindings(t *testing.T, glob string) []string {
	t.Helper()
	files, err := filepath.Glob(glob)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	type literal struct {
		key string
		re  *regexp.Regexp
	}
	var literals []literal
	for _, k := range tableKeys() {
		q := regexp.QuoteMeta(`"` + k + `"`)
		item := `^\s*case\s+(?:(?:"[^"]*"|[\w.]+\([^()]*\)|[\w.]+)\s*,\s*)*` + q + `\s*[,:]`
		literals = append(literals, literal{k, regexp.MustCompile(item + `|[!=]=\s*` + q + `|` + q + `\s*[!=]=`)})
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "keymap.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			for _, l := range literals {
				if l.re.MatchString(line) {
					found = append(found, f+":"+strconv.Itoa(i+1)+" spells the table key "+l.key+"; use the keymap: "+strings.TrimSpace(line))
				}
			}
		}
	}
	return found
}

// keyLiteralFindings lists the key literals of the files matching glob.
func keyLiteralFindings(t *testing.T, glob string) []string {
	t.Helper()
	files, err := filepath.Glob(glob)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "keymap.go" {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if keyLiteral.MatchString(line) {
				found = append(found, f+":"+strconv.Itoa(i+1)+" spells a key value; use the keymap: "+strings.TrimSpace(line))
			}
		}
	}
	return found
}

// A letter of an own key binding cannot take the key of an action: tui.yaml keeps a letter from before the
// table gained it, the editor drops the entry with a reason, and the other entries stay in force.
func TestAnOwnLetterOnATakenKeyIsDroppedAndTheRestStays(t *testing.T) {
	keepKeys(t)
	own := map[action]string{actHelp: "l", actLock: "Y", actSave: "f7"}
	usable, errs := keymap.Resolve(own)
	if len(errs) != 2 || len(usable) != 1 || usable[actSave] != "f7" {
		t.Fatalf("usable = %v, errors = %v, want f7 kept and both letters refused", usable, errs)
	}
	applyKeys(usable)
	for a, key := range map[action]string{actLogs: "l", actApproveAll: "Y", actHelp: "?", actLock: "ctrl+l", actSave: "F7"} {
		if got := keyLabel(a); got != key {
			t.Errorf("%s acts on %q, want %q", a, got, key)
		}
	}
}

// The shortcut column of the command line shows the binding in force, also after a rebinding, and the
// descriptions name no key.
func TestPaletteShortcutsFollowTheKeymap(t *testing.T) {
	rebind(t, actQuit, "Z")
	rebind(t, actSetup, "ctrl+x")
	m := paletteModel(t, 150, 42)
	m.prefs.Icons = kitprefs.IconsNone
	view := ansi.Strip(m.render())
	for _, name := range []string{"Start the guided setup", "Open Connections"} {
		line := lineWith(view, name)
		if line == "" {
			t.Fatalf("palette lacks %q:\n%s", name, view)
		}
		_, line, _ = strings.Cut(line, "║") // the frame of the palette, beside which the screen goes on
		if strings.Contains(line, "(") {
			t.Errorf("the description names a key: %q", line)
		}
	}
	if line := lineWith(view, "Start the guided setup"); !shortcutIs(line, "ctrl+x") {
		t.Errorf("the setup shortcut is not the bound key: %q", line)
	}
	if line := lineWith(view, "Open Connections"); !shortcutIs(line, "3") {
		t.Errorf("the area shortcut is not its digit: %q", line)
	}
	typeText(t, m, "quit")
	if line := lineWith(ansi.Strip(m.render()), "Leave the editor"); !shortcutIs(line, "Z") || strings.Contains(line, "(") {
		t.Errorf("the quit row = %q", line)
	}
	if !strings.Contains(view, ": search or run a command…") {
		t.Errorf("the input line does not start with the colon:\n%s", view)
	}
}

func lineWith(view, text string) string {
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, text) {
			return l
		}
	}
	return ""
}

// A footer names every fixed key through the table: a rebound key, an arrow and a digit range show as bound.
func TestFooterNamesFixedKeysFromTheTable(t *testing.T) {
	rebind(t, actQuit, "Z")
	rebind(t, actNew, "N")
	rebind(t, actUp, "ctrl+x")
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m.screen, m.section, m.navZone = screenNav, sectionOverview, optionBar(false)
	if foot := flatText(footerText(m)); !strings.Contains(foot, "Z quit") {
		t.Errorf("no button quits with the bound key: %s", foot)
	}
	press(t, m, "k")
	if view := flatText(m.render()); !strings.Contains(view, "1-6 ") {
		t.Errorf("the action overview does not name the digits of the areas:\n%s", view)
	}
	if got := keyLabel(actUp) + "/" + keyLabel(actDown); got != "ctrl+x/↓" {
		t.Errorf("label = %q", got)
	}
	if got := footerKeys("{up}/{down} move · {area} open · {pageup}/{pagedown} page"); got != "ctrl+x/↓ move · 1-6 open · pgup/pgdown page" {
		t.Errorf("footerKeys = %q", got)
	}
	if got := keyLabel(actLeft) + keyLabel(actRight); got != "←→" {
		t.Errorf("arrows = %q", got)
	}
}

// The footer names the action overview through the binding in force.
func TestFooterNamesTheBoundActionsKey(t *testing.T) {
	rebind(t, actActions, "f3")
	m, _, _ := newModel(t)
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	if foot := ansi.Strip(footerText(m)); !strings.Contains(foot, "F3 actions") || strings.Contains(foot, "k actions") {
		t.Errorf("footer = %q", foot)
	}
}

// Every key a click on a footer group may send is read from the same names the footer draws.
func TestFooterButtonsReadKeyNamesFromTheTable(t *testing.T) {
	for name, code := range map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "F6": tea.KeyF6, "F8": tea.KeyF8} {
		if k, ok := keyPress(name); !ok || k.Code != code {
			t.Errorf("keyPress(%q) = %v, %v", name, k, ok)
		}
	}
	for _, name := range []string{"↑", "←", "1", "up", "F13", "1-6"} {
		if _, ok := keyPress(name); ok {
			t.Errorf("keyPress(%q) is a button key", name)
		}
	}
}

// shortcutIs reports whether the shortcut column of a palette row, the last cell before the frame, is key.
func shortcutIs(line, key string) bool {
	fields := strings.Fields(unbarred(line))
	return len(fields) >= 2 && fields[len(fields)-2] == key
}
