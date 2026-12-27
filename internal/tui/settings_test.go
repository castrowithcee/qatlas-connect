package tui

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-connect/internal/uiprefs"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// lockedVaultModel is an editor over an encrypted vault that is locked, with preferences stored at the
// returned path.
func lockedVaultModel(t *testing.T) (*Model, string) {
	t.Helper()
	// A save applies the theme of the form to the whole process.
	restoreRenderer(t)
	dir := filepath.Join(t.TempDir(), "qconnect")
	mustNoError(t, newTestStore(t, filepath.Join(dir, "config.yaml")).Save(newTestConfig(t)))
	m, _ := newEncryptedVaultModel(t, dir, "hunter2", false)
	path := kitprefs.Path(dir)
	m.prefs = defaultPrefs()
	m.savePrefs = savePrefsTo(path)
	return m, path
}

func savePrefsTo(path string) func(base, next kitprefs.Prefs) (kitprefs.Prefs, error) {
	return func(base, next kitprefs.Prefs) (kitprefs.Prefs, error) {
		return uiprefs.Save(path, base, next, PrefsSchema())
	}
}

func TestGeneralSavesWithoutAdminSession(t *testing.T) {
	useColour(t)
	restoreRenderer(t)
	t.Setenv("NO_COLOR", "")
	m, path := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	if m.screen != screenForm || m.section != sectionGeneral {
		t.Fatalf("General = screen %v section %v, want its form", m.screen, m.section)
	}
	labels := []string{m.fields[0].label, m.fields[1].label, m.fields[2].label, m.fields[3].label}
	if strings.Join(labels, ",") != "theme,start view,icons,language" {
		t.Fatalf("rows = %v", labels)
	}
	stepChoice(t, m, 2) // theme: qatlas light
	press(t, m, "tab")
	stepChoice(t, m, 1)
	press(t, m, "tab")
	stepChoice(t, m, 1) // icons: nerdfont
	pump(t, m, "ctrl+s")
	if m.screen == screenAdminAuth || m.adminAuth != nil {
		t.Fatalf("saving the preferences asked for the admin session (screen %v)", m.screen)
	}
	if m.fail != "" || !strings.HasPrefix(m.said(), "Saved") {
		t.Fatalf("status %q fail %q, want it saved", m.said(), m.fail)
	}
	got, warnings := kitprefs.Load(path, PrefsSchema())
	want := kitprefs.Prefs{Theme: uiprefs.ThemeQatlasLight, Start: "library", Icons: kitprefs.IconsNerdFont,
		Language: kitprefs.LanguageEnglish, MouseEnabled: true, Navigation: kitprefs.NavigationTabs, FooterRows: 2}
	if !reflect.DeepEqual(got, want) || len(warnings) != 0 {
		t.Fatalf("stored = %+v %v, want %+v", got, warnings, want)
	}
	if !reflect.DeepEqual(m.prefs, want) {
		t.Errorf("model prefs = %+v, want %+v", m.prefs, want)
	}
	if styles.Palette() != paletteOfTheme(uiprefs.ThemeQatlasLight, currentProfile(), nil) || !styles.filled {
		t.Error("the theme did not change at once")
	}
	if m.formDirty() {
		t.Error("the saved form still counts as changed")
	}
}

// The theme row offers the terminal theme, the qatlas themes and the built-in schemes, and no background row is left.
func TestGeneralOffersTheThemes(t *testing.T) {
	m, _ := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	for _, f := range m.fields {
		if f.label == "background" || f.label == "color scheme" {
			t.Errorf("the General page still has the row %q", f.label)
		}
	}
	theme := m.fields[0]
	if theme.label != themeLabel || strings.Join(theme.choices, ",") != strings.Join(themeSet.Names(), ",") ||
		strings.Join(theme.choices[:3], ",") != "terminal,qatlas dark,qatlas light" ||
		theme.choices[theme.index] != kittui.ThemeTerminal {
		t.Errorf("theme row = %q %v at %d, want the registry on terminal, led by qatlas dark and qatlas light",
			theme.label, theme.choices, theme.index)
	}
}

// Saving the terminal theme after another one asks the terminal for its colours, as the start does.
func TestSavingTheTerminalThemeAsksForTheColours(t *testing.T) {
	restoreRenderer(t)
	setProfile(kittui.ProfileTrueColor)
	t.Setenv("NO_COLOR", "")
	m, _ := lockedVaultModel(t)
	m.prefs.Theme = uiprefs.ThemeQatlasDark
	openSectionByName(t, m, sectionGeneral)
	stepChoice(t, m, -1) // theme: terminal
	cmd := m.saveGeneral(false)
	if m.prefs.Theme != kittui.ThemeTerminal || cmd == nil {
		t.Fatalf("theme %q, command %v; want terminal and the question to the terminal", m.prefs.Theme, cmd)
	}
	if _, ok := cmd().(tea.BatchMsg); !ok {
		t.Error("the save does not ask for both colours")
	}
	if again := m.saveGeneral(false); again != nil {
		t.Error("saving the terminal theme again asks the terminal again")
	}
}

func TestGeneralWithThemeFieldFitsSmallTerminal(t *testing.T) {
	restoreRenderer(t)
	m, _ := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	m.Update(tea.WindowSizeMsg{Width: minimumWidth, Height: minimumHeight})
	view := m.render()
	lines := strings.Split(view, "\n")
	if len(lines) > minimumHeight || m.tooSmall {
		t.Fatalf("%d lines at height %d, too small %v\n%s", len(lines), minimumHeight, m.tooSmall, view)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 40 {
			t.Errorf("line %d is %d cells wide at width 40", i, w)
		}
	}
	if !strings.Contains(view, "theme") {
		t.Errorf("the theme field is not on screen:\n%s", view)
	}
}

func TestGeneralSaveFailureIsReportedNotFatal(t *testing.T) {
	m, _ := lockedVaultModel(t)
	m.savePrefs = func(kitprefs.Prefs, kitprefs.Prefs) (kitprefs.Prefs, error) {
		return kitprefs.Prefs{}, errors.New("disk full")
	}
	openSectionByName(t, m, sectionGeneral)
	stepChoice(t, m, 1)
	pump(t, m, "ctrl+s")
	if !strings.Contains(m.fail, "disk full") || m.screen != screenForm {
		t.Errorf("fail %q screen %v, want the error shown on the form", m.fail, m.screen)
	}
	if !reflect.DeepEqual(m.prefs, defaultPrefs()) {
		t.Errorf("prefs = %+v after a failed save", m.prefs)
	}
}

func TestGeneralLeaveQuestionSavesWithoutAdminSession(t *testing.T) {
	m, path := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	stepChoice(t, m, 2) // qatlas light
	pump(t, m, "esc")
	if m.screen != screenLeave {
		t.Fatalf("esc on a changed form = screen %v, want the leave question", m.screen)
	}
	pump(t, m, "ctrl+s")
	if m.screen != screenNav || m.screen == screenAdminAuth {
		t.Fatalf("after saving from the leave question: screen %v, want the tab line", m.screen)
	}
	if got, _ := kitprefs.Load(path, PrefsSchema()); got.Theme != uiprefs.ThemeQatlasLight {
		t.Errorf("stored theme = %q, want qatlas light", got.Theme)
	}
}

func TestGeneralHasNoFreeText(t *testing.T) {
	m, _ := lockedVaultModel(t)
	openSectionByName(t, m, sectionGeneral)
	for _, f := range m.fields {
		if f.kind != fieldChoice && f.kind != fieldKey {
			t.Errorf("row %q is neither a choice nor a key", f.label)
		}
	}
}

func TestAdvancedActionsStillNeedTheAdminSession(t *testing.T) {
	for _, tc := range []struct {
		section section
		action  string
	}{
		{sectionTransfer, pageActionExport},
		{sectionTransfer, pageActionImport},
		{sectionVault, vaultActionPassphrase},
	} {
		m, _ := lockedVaultModel(t)
		openSectionByName(t, m, tc.section)
		found := false
		for i, f := range m.fields {
			if f.kind == fieldVaultAction && f.action == tc.action {
				m.focus, found = i, true
			}
		}
		if !found {
			t.Fatalf("%v has no %s row", tc.section.title(), tc.action)
		}
		pump(t, m, "enter")
		want := screenAdminAuth
		if tc.section == sectionVault {
			// A vault action asks for the vault's own passphrase in its masked prompt, unchanged.
			want = screenVaultOffer
		}
		if m.screen != want {
			t.Errorf("%s from %s = screen %v, want screen %v", tc.action, tc.section.title(), m.screen, want)
		}
	}
}

func TestUpdatePageSaysWhyItCannotUpdate(t *testing.T) {
	m, _ := lockedVaultModel(t)
	openSectionByName(t, m, sectionUpdate)
	pump(t, m, "enter")
	if m.screen != screenForm || !strings.Contains(m.said(), "cannot update itself") {
		t.Errorf("screen %v status %q, want the reason on the page", m.screen, m.said())
	}
}

func TestSettingsSubTabsInOrderWithAdvancedBar(t *testing.T) {
	m, _ := lockedVaultModel(t)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	want := []section{sectionGeneral, sectionVault, sectionDefaults, sectionTransfer, sectionUpdate, sectionSelftest}
	if got := areaSections[areaSettings]; len(got) != len(want) {
		t.Fatalf("Settings sections = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Settings sections = %v, want %v", got, want)
			}
		}
	}
	m.screen = screenNav
	pump(t, m, "6")
	if m.section != sectionGeneral {
		t.Fatalf("digit 6 opened %v, want General first", m.section.title())
	}
	m.screen = screenNav
	if line := shown(subTabLine(m)); !strings.Contains(strings.Join(strings.Fields(line), " "), "(General) | Vault Defaults Transfer Update Self-test") {
		t.Errorf("option bar = %q", line)
	}
	m.screen, m.navZone = screenNav, optionBar(true)
	for _, s := range want[1:] {
		pump(t, m, "right")
		if m.section != s {
			t.Fatalf("right moved to %v, want %v", m.section.title(), s.title())
		}
	}
	pump(t, m, "right")
	if m.section != sectionGeneral {
		t.Errorf("right after the last page = %v, want it to wrap to General", m.section.title())
	}
	// At 40 columns the bar falls back to the active page alone and stays within the width.
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 14})
	if line := subTabLine(m); lipgloss.Width(line) > 40 || !strings.Contains(ansi.Strip(line), "(General)") {
		t.Errorf("narrow option bar = %q", line)
	}
}

func TestIconsKeepTheNameVisible(t *testing.T) {
	m, _ := lockedVaultModel(t)
	for _, width := range []int{40, 60, 100} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 28})
		m.prefs.Icons = kitprefs.IconsNone
		plain := tabLine(m)
		for _, id := range areaIcons {
			if strings.Contains(plain, iconTable[id].unicode) || strings.Contains(plain, iconTable[id].nerd) {
				t.Errorf("width %d: icons shown although the preference is none", width)
			}
		}
		for _, value := range []string{kitprefs.IconsUnicode, kitprefs.IconsNerdFont} {
			m.prefs.Icons = value
			for _, s := range []section{sectionOverview, sectionConnections, sectionSettings()} {
				m.section = s
				line := tabLine(m)
				a := s.area()
				// A short line gives up the icons before anything else; the name of the active area stays.
				if !strings.Contains(line, a.title()) || width >= 100 && !strings.Contains(line, m.icon(areaIcons[a])) {
					t.Errorf("width %d, %s, area %s: tab line lacks icon or name: %q", width, value, a.title(), line)
				}
				if lipgloss.Width(line) > width {
					t.Errorf("width %d, %s: tab line is %d cells wide", width, value, lipgloss.Width(line))
				}
			}
		}
	}
}

func sectionSettings() section { return areaSections[areaSettings][0] }

func TestStartViewFromPreferencesOpensThatArea(t *testing.T) {
	m, _ := lockedVaultModel(t)
	m.prefs.Start = "connections"
	a, ok := areaByName(m.prefs.Start)
	if !ok {
		t.Fatal("connections is not an area")
	}
	m.start = a
	m.Init()
	if m.section != sectionConnections {
		t.Errorf("section = %v, want connections", m.section.title())
	}
}

// The state row of the vault page names the state in words, with and without colour, and the page fits every
// size.
func TestVaultStateOfTheSettingsNamesTheState(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		restoreRenderer(t)
		t.Setenv("NO_COLOR", "")
		useDarkColours()
		if noColor {
			withNoColor(t)
		}
		m, _, _ := newModel(t)
		openVaultSection(t, m)
		want := m.vaultStateText()
		for _, size := range []struct {
			width, height int
			shown         bool
		}{{120, 40, true}, {80, 24, true}, {40, minimumHeight, false}} {
			m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
			view := m.render()
			assertViewFits(t, view, size.width, size.height)
			plain := ansi.Strip(view)
			if size.shown && !strings.Contains(plain, want) {
				t.Errorf("%dx%d noColor=%v: the vault state does not name %q:\n%s", size.width, size.height, noColor, want, plain)
			}
			if noColor && plain != view {
				t.Errorf("%dx%d: NO_COLOR still emits escape sequences", size.width, size.height)
			}
		}
	}
}

func TestUpdatePageNamesRunningVersion(t *testing.T) {
	m, _ := lockedVaultModel(t)
	m.version = "1.2.3"
	openSectionByName(t, m, sectionUpdate)
	if view := m.render(); !strings.Contains(view, "qconnect 1.2.3") {
		t.Errorf("the Update page does not name the running version:\n%s", view)
	}
}

// The long explanation of the icons preference shows the glyphs and where to get a font.
func TestIconsExplanationShowsTestCharactersAndFontHint(t *testing.T) {
	eachLanguage(t, func(t *testing.T) {
		f := choiceField(iconsLabel, []string{kitprefs.IconsUnicode, kitprefs.IconsNerdFont, kitprefs.IconsNone}, kitprefs.IconsUnicode)
		for name, got := range map[string]string{
			"detail": f.withDetail(iconsDetail()).detail,
		} {
			for _, icon := range nerdAreaGlyphs() {
				if !strings.Contains(got, icon) {
					t.Errorf("%s lacks the test character %q: %q", name, icon, got)
				}
			}
			if !strings.Contains(got, "https://www.nerdfonts.com") {
				t.Errorf("%s lacks the font URL: %q", name, got)
			}
		}
	})
}
