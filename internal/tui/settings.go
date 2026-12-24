package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/uiprefs"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	kitprefs "github.com/castrowithcee/qatlas-kit/uiprefs"
)

// iconsTest explains the nerdfont value with the glyphs themselves.
func iconsTest() string { return fmt.Sprintf(tr(tIconsTest), strings.Join(nerdAreaGlyphs(), " ")) }

// iconsDetail is the long explanation of the icons preference.
func iconsDetail() string { return tr(tIconsDetail) + ". " + iconsTest() }

// Labels of the General form.
const (
	themeLabel = "theme"
	startLabel = "start view"
	iconsLabel = "icons"
	langLabel  = "language"
	mouseLabel = "mouse"
	navLabel   = "navigation"
)

// Actions of the Transfer, Update and Self-test pages, run by an action row.
const (
	pageActionExport  = "export"
	pageActionImport  = "import"
	pageActionUpdate  = "update"
	pageActionVersion = "version"
	// pageActionSelftest is followed by the scenario name.
	pageActionSelftest = "selftest:"
)

// isPage reports whether s is a settings page: a form without a list, opened directly.
func (s section) isPage() bool {
	switch s {
	case sectionVault, sectionGeneral, sectionTransfer, sectionUpdate, sectionSelftest:
		return true
	}
	return false
}

// runsOnly reports whether s is a settings page of action rows only, with nothing to save.
func (s section) runsOnly() bool {
	return s == sectionTransfer || s == sectionUpdate || s == sectionSelftest
}

// pageTitle is the heading of the form of a settings page.
func (s section) pageTitle() string {
	switch s {
	case sectionGeneral:
		return tr(tPageGeneral)
	case sectionTransfer:
		return tr(tPageTransfer)
	case sectionUpdate:
		return tr(tPageUpdate)
	case sectionSelftest:
		return tr(tPageSelftest)
	}
	return s.title()
}

// pagePreview reports whether a settings page is chosen while the tab line keeps the focus: its form is
// the preview, drawn without a focused row, and the first way into it only moves the focus there.
func (m *Model) pagePreview() bool {
	return m.screen == screenNav && m.section.isPage() && m.fields != nil
}

// openPageForm builds the form of the active settings page fresh, so it shows what is true now.
func (m *Model) openPageForm() tea.Cmd {
	if m.section == sectionVault {
		return m.openVaultForm()
	}
	m.editing = ""
	m.endKeyCapture()
	m.screen = screenForm
	switch m.section {
	case sectionGeneral:
		m.fields = m.generalFields()
	case sectionTransfer:
		m.fields = m.transferFields()
	case sectionUpdate:
		m.fields = m.updateFields()
	default:
		m.fields = m.selftestFields()
	}
	m.focus = max(m.firstEditable(), 0)
	m.keepPristine()
	return nil
}

// generalFields are the rows of the General form: finite choices only, so nothing is typed.
func (m *Model) generalFields() []field {
	prefs := m.prefs
	// Loaded preferences always name a theme; without one none were loaded.
	if prefs.Theme == "" {
		prefs = defaultPrefs()
	}
	start := prefs.Start
	if _, ok := areaByName(start); !ok {
		start = uiprefs.DefaultStart
	}
	mouse := uiprefs.ChoiceMouseOn
	if !prefs.MouseEnabled {
		mouse = uiprefs.ChoiceMouseOff
	}
	fields := []field{
		choiceField(themeLabel, themeSet.Names(), themeOrDefault(prefs.Theme)).
			withHint(tr(tThemeHint)).
			withDetail(tr(tThemeDetail)),
		choiceField(startLabel, startNames(), start).
			withHint(tr(tStartHint)),
		choiceField(iconsLabel, []string{kitprefs.IconsUnicode, kitprefs.IconsNerdFont, kitprefs.IconsNone}, prefs.Icons).
			withHint(tr(tIconsHint)).
			withDetail(iconsDetail()),
		choiceField(langLabel, []string{kitprefs.LanguageEnglish, kitprefs.LanguageGerman, kitprefs.LanguageSystem}, prefs.Language).
			withHint(tr(tLanguageHint)).
			withDetail(tr(tLanguageDetail)),
		choiceField(mouseLabel, []string{uiprefs.ChoiceMouseOn, uiprefs.ChoiceMouseOff}, mouse).
			withHint(tr(tMouseHint)).
			withDetail(tr(tMouseDetail)),
		choiceField(navLabel, PrefsSchema().Navigations, prefs.Navigation).
			withHint(tr(tNavigationHint)).
			withDetail(tr(tNavigationDetail)),
	}
	return m.groupSections(append(fields, keyFields(prefs.Keys)...), -1)
}

// saveGeneral stores the preferences on this device. It needs neither an admin session nor the vault's
// passphrase: the file is not part of the configuration. leave says the save came from the leave question,
// which goes on to the tab line afterwards.
func (m *Model) saveGeneral(leave bool) tea.Cmd {
	base := m.prefs
	if base.Theme == "" {
		base = defaultPrefs()
	}
	next := base
	next.Theme, next.Start, next.Icons = m.fieldValue(themeLabel), m.fieldValue(startLabel), m.fieldValue(iconsLabel)
	next.Language, next.MouseEnabled = m.fieldValue(langLabel), m.fieldValue(mouseLabel) != uiprefs.ChoiceMouseOff
	next.Navigation = m.fieldValue(navLabel)
	// A key bound to an action without a row stays as it was.
	bound := m.keysOfForm()
	for action, key := range base.Keys {
		if _, row := bound[action]; !row {
			bound[action] = key
		}
	}
	keys, errs := keymap.Resolve(bound)
	if len(errs) > 0 {
		m.unsay()
		m.fail = errs[0].Error()
		return nil
	}
	next.Keys = keys
	if m.savePrefs == nil {
		m.unsay()
		m.fail = tr(tSettingsCannotSaveHere)
		return nil
	}
	// What another window saved meanwhile comes back with next and applies here too.
	next, err := m.savePrefs(base, next)
	if err != nil {
		m.unsay()
		var taken *kittui.BindingError
		if errors.As(err, &taken) {
			m.fail = taken.Error()
			return nil
		}
		m.fail = tr(tSettingsSaveFailed, m.redactor.Apply(err.Error()))
		return nil
	}
	before := themeOrDefault(m.prefs.Theme)
	m.prefs = next
	applyTheme(next.Theme)
	// Switching to the terminal theme asks the terminal for its colours again; until it answers the theme
	// draws without fills.
	var query tea.Cmd
	if before != next.Theme {
		query = terminalColourQuery(next.Theme)
	}
	applyKeys(next.Keys)
	// The language applies at once: the messages and the form below are drawn in it.
	setLanguage(next.Language)
	m.clearMessages()
	m.done(tr(tSettingsSaved))
	// The mouse mode of the terminal follows the preference with the next view (see mouseMode).
	if leave {
		return tea.Batch(query, m.showList())
	}
	return tea.Batch(query, m.openPageForm())
}

// pageAction is a row that runs one of the existing flows at once on enter.
func pageAction(action, label, hint, detail string) field {
	return vaultActionField(action, label, hint, detail)
}

func (m *Model) transferFields() []field {
	return []field{
		pageAction(pageActionExport, "export", tr(tExportHint), tr(tExportDetail)),
		pageAction(pageActionImport, "import", tr(tImportHint), tr(tImportDetail)),
	}
}

func (m *Model) updateFields() []field {
	status := tr(tUpdateNoneKnown)
	if reason := m.updateUnavailable(); reason != "" {
		status = reason
	}
	if m.updateOffered() {
		status = tr(tUpdateAvailableRow, m.release.Current, m.release.Latest)
	}
	return []field{
		textField("version", "qconnect "+m.runningVersion(), true),
		textField("release", status, true),
		pageAction(pageActionUpdate, "install update", tr(tUpdateInstallHint), tr(tUpdateInstallDetail)),
		pageAction(pageActionVersion, "choose version", tr(tVersionChooseHint), tr(tVersionChooseDetail)),
	}
}

func (m *Model) selftestFields() []field {
	var fields []field
	for _, sc := range m.selftest.list() {
		fields = append(fields, pageAction(pageActionSelftest+sc.Name, sc.Name, tr(tSelftestHint), tr(tSelftestDetail, sc.Summary)))
	}
	if len(fields) == 0 {
		fields = append(fields, textField("selftest", tr(tSelftestNone), true))
	}
	return fields
}

// runPageAction starts the flow of a Transfer, Update or Self-test row. It reports false for an action that
// is not one of theirs. The flows keep their own rules, among them the admin session and updateBlocker.
func (m *Model) runPageAction(action string) (tea.Cmd, bool) {
	switch {
	case action == pageActionExport:
		return m.askExport(), true
	case action == pageActionImport:
		return m.askImport(), true
	case action == pageActionUpdate:
		if reason := m.updateUnavailable(); reason != "" {
			m.clearMessages()
			m.warn(reason)
			return nil, true
		}
		m.askUpdate()
		return nil, true
	case action == pageActionVersion:
		return m.openVersions(), true
	case strings.HasPrefix(action, pageActionSelftest):
		return m.startSelftest(strings.TrimPrefix(action, pageActionSelftest)), true
	}
	return nil, false
}
