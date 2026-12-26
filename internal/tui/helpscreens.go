package tui

import (
	"slices"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The help screen IDs name what a person can look at when they open the help, so each page can answer for one.
// helpScreens gives the IDs of the screen open now from the most specific to the most general, and
// allHelpScreens lists every ID there is. Both read the same tables:
//
//	<area>                        an area, such as "library"
//	<area>/<section>              a sub-tab of an area with several, such as "library/services"
//	<tab>/<state>                 a state of a tab, one of sectionStates, such as "library/services/empty"
//	setup/<step>                  a step of the guided setup
//	export/<step>, import/<step>  a step of the export or the import
//	choose/<what>, targets, ...   a list or table over the screen, or a screen of its own
//	dialog:<title>                a question or a dialog with an input, by the ID of its title text

// How a screen names itself in screenHelps besides an ID of its own.
const (
	// helpBySection: the screen is a state of the section shown, see sectionStates.
	helpBySection = "·section"
	// helpByQuestion: the screen is the question it asks, named by the title of its dialog.
	helpByQuestion = "·question"
	// helpByFlow: the screen is a step of the guided setup, the export or the import.
	helpByFlow = "·flow"
)

// IDs of the lists, tables and other parts that stand over a screen, or are a screen of their own.
const (
	helpChooseProvider = "choose/provider"
	helpChooseTemplate = "choose/template"
	helpChooseVersion  = "choose/version"
	helpChooseValue    = "choose/value"
	helpChooseTools    = "choose/tools"
	helpLogFilter      = "logs/filter"
	helpLogDate        = "logs/date"
	helpInfo           = "info"
	helpCommand        = "command"
	helpActions        = "actions"
	helpTargets        = "targets"
	helpTargetsAdd     = "targets/add"
	helpTargetsPick    = "targets/pick"
	helpTargetsEdit    = "targets/edit"
	helpTargetsLabels  = "targets/labels"
	helpPaths          = "paths"
	helpRename         = "rename"
	helpFindings       = "findings"
	// helpLeaveQuit is the leave question that asks before the editor quits.
	helpLeaveQuit = "dialog:" + string(tAskLeave) + "/quit"
)

// overlayHelps are the parts that stand over a screen and name themselves by one ID, which the screens that
// are no overlay do not already name in screenHelps.
var overlayHelps = []string{helpLogFilter, helpLogDate, helpInfo, helpCommand, helpActions, helpChooseTools,
	helpChooseTemporary, helpChooseDuration, helpTargetsAdd, helpTargetsPick, helpTargetsEdit, helpTargetsLabels, helpLeaveQuit}

// screenHelps names every screen: by one of the markers above or by an ID of its own. A screen without an entry
// has no ID, which the tests refuse.
var screenHelps = [screenCount]string{
	screenNav:         helpBySection,
	screenList:        helpBySection,
	screenForm:        helpBySection,
	screenConfirm:     helpBySection,
	screenSecret:      helpByQuestion,
	screenVaultOffer:  helpByQuestion,
	screenAdminAuth:   helpByQuestion,
	screenPicker:      helpChooseValue,
	screenSummary:     helpByFlow,
	screenProviders:   helpChooseProvider,
	screenLeave:       helpByQuestion,
	screenUpdate:      helpByQuestion,
	screenVersions:    helpChooseVersion,
	screenRestart:     helpByQuestion,
	screenTargets:     helpTargets,
	screenPaths:       helpPaths,
	screenVaultUnlock: helpByQuestion,
	screenLogs:        helpBySection,
	screenLogDetail:   helpBySection,
	screenTemplate:    helpChooseTemplate,
	screenRename:      helpRename,
	screenFindings:    helpFindings,
	screenTransfer:    helpByFlow,
	screenSelftest:    helpBySection,
	screenCerts:       helpByQuestion,
	screenCertTrust:   helpByQuestion,
	screenFirstVault:  helpByQuestion,
}

// The states a section can be in, which look or act differently.
const (
	helpStateList    = "list"
	helpStateEmpty   = "empty"
	helpStateForm    = "form"
	helpStatePayload = "payload"
	helpStateDetail  = "detail"
	helpStateRun     = "run"
	helpStateRequest = "request"
)

// sectionStates are the states each section has besides its tab: a list with entries, an empty one, the form
// of an entry and the detail of one; the Approvals also show the detail of a request. A page section (Vault,
// General, Transfer, Update) and the Overview are their tab alone, but the self-test also has the screen of a
// run.
var sectionStates = [sectionCount][]string{
	sectionServices:    {helpStateList, helpStateEmpty, helpStateForm, helpStateDetail},
	sectionCredentials: {helpStateList, helpStateEmpty, helpStateForm, helpStatePayload, helpStateDetail},
	sectionConnections: {helpStateList, helpStateEmpty, helpStateForm, helpStateDetail},
	sectionDefaults:    {helpStateList, helpStateEmpty, helpStateForm},
	sectionApprovals:   {helpStateList, helpStateEmpty, helpStateDetail, helpStateRequest},
	sectionTokens:      {helpStateList, helpStateEmpty, helpStateForm, helpStateDetail},
	sectionLogs:        {helpStateList, helpStateEmpty, helpStateDetail},
	sectionSelftest:    {helpStateRun},
}

// dialogTitles are the title texts of the questions and the dialogs with an input. The test of the sources
// requires every title of an ask to be in it.
var dialogTitles = []textID{
	tAskApproveAll, tAskDelete, tAskKeepUnlocked, tAskLeave, tAskLock, tAskMigrate, tAskMigrateDelete,
	tAskProfile, tAskRemovePath, tAskRemoveSecret, tAskRemoveTarget, tAskRename, tAskRestart, tAskRestore, tAskRevoke,
	tAskTakeover, tAskUpdate, tAskVersion, tAdminTitleSave, tAdminTitleUnlock, tConnTestTitle, tExportFileTitle, tExportPassConfirmTitle, tExportPassTitle,
	tImportFileTitle, tMigratePassphraseTitle, tPathAddDirTitle, tPathAddTitle, tPathEditDirTitle, tPathEditTitle,
	tSecretTitle, tUnlockTitle, tVaultConfirmTitle, tVaultCurrentTitle, tVaultEncryptingTitle, tVaultNewTitle,
	tVaultOfferTitle, tFormCertsTitle, tCertTrustTitle, tDeviceTitle, tFirstVaultTitle, tFirstPassphraseTitle,
	tLimitCustomTitle, tRecoveryTitle, tRecoveryMakeTitle, tRecoveryReplaceTitle, tRecoveryRemoveTitle, tResetTitle,
	tStartOverTitle,
}

// The names of the steps of the guided setup, the export and the import, in step order.
var (
	setupStepNames  = lowered(setupTitles[:])
	exportStepNames = [exportSteps]string{exportSelect: "select", exportMode: "mode", exportPassphrase: "passphrase",
		exportTarget: "target", exportPreview: "preview", exportResult: "result"}
	importStepNames = [importSteps]string{importFile: "file", importPassphrase: "passphrase", importMode: "mode",
		importPreview: "preview", importResult: "result", importApprove: "approve", importDelete: "delete"}
)

func lowered(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

func areaHelp(a area) string { return strings.ToLower(a.key()) }

// tabHelp is the ID of the tab of s: its sub-tab, or its area where that has no sub-tabs.
func tabHelp(s section) string {
	if len(areaSections[s.area()]) == 1 {
		return areaHelp(s.area())
	}
	return areaHelp(s.area()) + "/" + strings.ToLower(s.key())
}

func helpStateID(s section, state string) string { return tabHelp(s) + "/" + state }

func dialogHelp(title textID) string { return "dialog:" + string(title) }

// allHelpScreens lists every screen ID the interface can name.
func allHelpScreens() []string {
	var ids []string
	for a := area(0); a < areaCount; a++ {
		ids = append(ids, areaHelp(a))
	}
	for s := section(0); s < sectionCount; s++ {
		ids = append(ids, tabHelp(s))
		for _, state := range sectionStates[s] {
			ids = append(ids, helpStateID(s, state))
		}
	}
	for _, own := range screenHelps {
		if !strings.HasPrefix(own, "·") {
			ids = append(ids, own)
		}
	}
	for _, step := range setupStepNames {
		ids = append(ids, "setup/"+step)
	}
	for _, step := range exportStepNames {
		ids = append(ids, "export/"+step)
	}
	for _, step := range importStepNames {
		ids = append(ids, "import/"+step)
	}
	for _, title := range dialogTitles {
		ids = append(ids, dialogHelp(title))
	}
	ids = append(ids, overlayHelps...)
	slices.Sort(ids)
	return slices.Compact(ids)
}

// helpScreens are the IDs of the screen shown now, the most specific first: the part or question over the
// screen, the screen or its step, its state, its tab and its area.
func (m *Model) helpScreens() []string {
	ids := m.modalHelp()
	switch own := screenHelps[m.screen]; own {
	case helpBySection:
		ids = append(ids, m.stateHelp())
	case helpByFlow:
		ids = append(ids, m.flowHelp())
	case helpByQuestion:
	default:
		if m.screen == screenTargets {
			ids = append(ids, m.targetsHelp())
		}
		ids = append(ids, own)
	}
	if m.wizard != nil && m.screen != screenSummary {
		ids = append(ids, "setup/"+setupStepNames[m.wizard.step])
	}
	ids = append(ids, tabHelp(m.section), areaHelp(m.section.area()))
	return slices.Compact(slices.DeleteFunc(ids, func(id string) bool { return id == "" }))
}

// modalHelp names the part of the kit that stands over the screen: a question by the title of its ask, the
// lists, the explanation, the command line and the action overview by an ID of their own.
func (m *Model) modalHelp() []string {
	switch part := m.modal.(type) {
	case *kittui.Dialog:
		if q, ok := m.currentAsk(); ok && part == m.question {
			if q.title == tAskLeave && m.leaveQuit {
				return []string{helpLeaveQuit, dialogHelp(q.title)}
			}
			return []string{dialogHelp(q.title)}
		}
		if m.durationAsked() {
			// The one dialog that is no question of a screen.
			return []string{dialogHelp(tLimitCustomTitle)}
		}
	case *durationModal:
		return []string{helpChooseDuration}
	case *choiceModal:
		return []string{screenHelps[m.screen]}
	case *listModal:
		return m.valuePick.helpIDs()
	case *logBarModal:
		return []string{helpLogFilter}
	case *kittui.Form:
		return []string{helpLogDate}
	case *kittui.Explanation:
		return []string{helpInfo}
	case *commandModal:
		return []string{helpCommand}
	case *kittui.ActionOverview:
		return []string{helpActions}
	}
	return nil
}

// helpIDs names the picker open over the form.
func (p *valuePicker) helpIDs() []string {
	switch {
	case p == nil || p.tools == nil:
		return []string{helpChooseValue}
	case p.tools.inRow:
		return []string{helpChooseTemporary, helpChooseTools}
	}
	return []string{helpChooseTools, helpChooseValue}
}

// stateHelp is the state of the section that covers its screen: an entry list with or without entries, the
// form of an entry, the detail of one. It is empty for a section that is its tab alone and under a question.
func (m *Model) stateHelp() string {
	states := sectionStates[m.section]
	if len(states) == 0 {
		return ""
	}
	state := helpStateList
	switch {
	case m.screen == screenConfirm:
		if _, asking := m.currentAsk(); asking {
			return ""
		}
		state = helpStateDetail
		if m.requestDetail != "" {
			state = helpStateRequest
		}
	case m.screen == screenLogDetail || m.detailFocused():
		state = helpStateDetail
	case m.screen == screenSelftest:
		state = helpStateRun
	case m.screen == screenForm && m.isPayloadForm():
		state = helpStatePayload
	case m.screen == screenForm:
		state = helpStateForm
	case len(m.shownIDs()) == 0:
		state = helpStateEmpty
	}
	if !slices.Contains(states, state) {
		return ""
	}
	return helpStateID(m.section, state)
}

// shownIDs are the entries the list of the section shows now, the log entries for Logs.
func (m *Model) shownIDs() []kittui.ItemID {
	if m.section == sectionLogs && m.logs != nil {
		return m.logs.list.Shown()
	}
	return m.list.Shown()
}

// flowHelp is the step of the guided setup, the export or the import the screen is at.
func (m *Model) flowHelp() string {
	switch {
	case m.screen == screenSummary && m.wizard != nil:
		return "setup/" + setupStepNames[stepSummary]
	case m.imp != nil:
		return "import/" + importStepNames[m.imp.step]
	case m.export != nil:
		return "export/" + exportStepNames[m.export.step]
	}
	return ""
}

// targetsHelp is the part of the target list that is open: the menu that adds one, the picker of what a provider
// lists, the text line of an entry or the labels.
func (m *Model) targetsHelp() string {
	switch {
	case m.targetPick != nil:
		return helpTargetsPick
	case m.targetAdd != nil:
		return helpTargetsAdd
	case m.labelEdit:
		return helpTargetsLabels
	case m.targetEdit >= 0:
		return helpTargetsEdit
	}
	return ""
}
