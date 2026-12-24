package tui

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/projectpath"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Importing a file is ':import', on the same screen as the export. The editor only asks which file, its
// export passphrase, and the mode; the reading, the plan, the writing, and the approvals are manage.Service's.
// Like the export it is a managing action behind the admin session, and the plan is shown whole before
// anything is written.

// importStep is the question an import is at.
type importStep int

const (
	importFile importStep = iota
	importPassphrase
	importMode
	importPreview
	importResult
	importApprove
	importDelete
	importSteps
)

// importModeRows are the answers of the mode step.
var importModeRows = []struct {
	mode manage.ImportMode
	text textID
}{
	{manage.ImportModeCreate, tImportModeCreate},
	{manage.ImportModeMerge, tImportModeMerge},
	{manage.ImportModeOverwrite, tImportModeOverwrite},
}

// importPlanStage is why a plan is made.
type importPlanStage int

const (
	// planProbe reads the file with create mode to learn whether it needs a passphrase and whether it can be
	// read at all; its plan is dropped.
	planProbe importPlanStage = iota
	// planFinal makes the plan of the chosen mode that the preview shows.
	planFinal
)

// errImportNeedsPassphrase is what the probe's passphrase function answers, so an encrypted file is found
// by the core and not by a check of the editor's own.
var errImportNeedsPassphrase = errors.New("the file is encrypted and needs its export passphrase")

// importState is the import in progress, while screenTransfer shows it.
type importState struct {
	step importStep
	// from is the screen the import was started from and returns to.
	from screen
	// path is the file as asked for; passphrase is the typed export passphrase. It only ever reaches the
	// core's passphrase function and is cleared when the import ends.
	path, passphrase string
	// text is a pasted export, read instead of path where it is set.
	text       string
	encrypted  bool
	modeCursor int
	// plan is what the preview shows, and carries the secret values of the file until the import ends.
	plan *manage.ImportPlan
	// store is where the secrets of the plan go. keyringOff says the system keyring cannot be chosen, and
	// storeReplaced that the vault therefore stands in for it as the default.
	store                     string
	keyringOff, storeReplaced bool
	// lines and view are the preview or the result, one line each, and the scroll position in them.
	lines []string
	view  textScroll
	// working says why no key acts: "reading" the file or "writing" the import or approvals.
	working string
	// res is what the write did, for the approval; the report is what the vault holds open afterwards.
	res    manage.ImportResult
	report manage.ImportApproval
	// toApprove lists the connections the question approves; the flags are the questions still to ask.
	toApprove []string
	// proof is that of the write while the approval question is still to be answered.
	proof                         manage.AdminProof
	hasSecrets, sourceEncrypted   bool
	pendingApprove, pendingDelete bool
}

// importPlannedMsg carries the outcome of a planning back into the event loop.
type importPlannedMsg struct {
	plan  *manage.ImportPlan
	err   error
	stage importPlanStage
	// keyringErr is why the system keyring cannot take the secrets of plan.
	keyringErr error
}

// importDoneMsg carries the outcome of the write, and what the vault holds open for the imported connections.
type importDoneMsg struct {
	// proof is the one the write ran with.
	proof    manage.AdminProof
	res      manage.ImportResult
	err      error
	report   manage.ImportApproval
	reported bool
}

// importApprovedMsg carries the outcome of approving the imported connections.
type importApprovedMsg struct{ report manage.ImportApproval }

// askImport starts the import, once the admin session allows it.
func (m *Model) askImport() tea.Cmd {
	if work := m.updateBlocker(); work != "" {
		m.clearMessages()
		m.say(tr(tImportWait, work))
		return nil
	}
	return m.requireAdmin(func(manage.AdminProof) tea.Cmd { m.openImport(); return nil })
}

func (m *Model) openImport() {
	m.imp = &importState{from: m.screen}
	m.askImportFile()
	m.screen = screenTransfer
	m.clearMessages()
}

// askImportFile shows the path prompt, keeping what was typed.
func (m *Model) askImportFile() {
	e := m.imp
	m.dropQuestion()
	e.step = importFile
	e.encrypted, e.passphrase, e.text = false, "", ""
}

// askImportPassphrase shows the empty masked export passphrase prompt.
func (m *Model) askImportPassphrase() {
	e := m.imp
	m.dropQuestion()
	e.step = importPassphrase
	e.passphrase = ""
}

// closeImport leaves the import, dropping everything typed into it and the secrets of the plan.
func (m *Model) closeImport() {
	e := m.imp
	m.imp = nil
	m.screen = screenList
	if e != nil {
		e.passphrase, e.plan, e.text = "", nil, ""
		m.screen = e.from
	}
}

// cancelImport ends the import without a change.
func (m *Model) cancelImport() {
	m.closeImport()
	m.say(tr(tImportCancelled))
}

// dirty reports whether leaving now would drop a typed file name or answers; a written import loses nothing.
func (e *importState) dirty() bool {
	if e == nil || e.step >= importResult {
		return false
	}
	return e.step != importFile || e.path != ""
}

func (m *Model) updateTransfer(key tea.KeyPressMsg) tea.Cmd {
	if m.imp != nil {
		return m.updateImport(key)
	}
	return m.updateExport(key)
}

func (m *Model) updateImport(key tea.KeyPressMsg) tea.Cmd {
	e := m.imp
	if e == nil {
		m.screen = screenList
		return nil
	}
	if e.working != "" {
		return nil
	}
	if keyIs(key, actBack) {
		return m.importBack()
	}
	if keyIs(key, actSave) {
		switch e.step {
		case importFile, importPassphrase, importMode, importResult:
			// F2 goes on like enter, which also confirms the one-line dialogs.
			key = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
	}
	switch e.step {
	case importFile, importPassphrase:
		// Only F2 of the leave question reaches a one-line step here; its dialog takes every key itself.
		if keyIs(key, actEnter) {
			return m.answerTransfer(actEnter)
		}
	case importMode:
		return m.updateImportMode(key)
	case importPreview:
		return m.updateImportPreview(key)
	case importResult:
		if keyIs(key, actEnter) {
			m.importNext()
			return nil
		}
		e.view.scroll(key, halfPage(m.height))
	case importApprove:
		switch {
		case keyIs(key, actYes):
			return m.runImportApprove()
		case keyIs(key, actNo):
			m.declineImportApproval()
		default:
			e.view.scroll(key, halfPage(m.height))
		}
	case importDelete:
		switch {
		case keyIs(key, actYes):
			m.deleteImportSource(true)
		case keyIs(key, actNo):
			m.deleteImportSource(false)
		default:
			e.view.scroll(key, halfPage(m.height))
		}
	}
	return nil
}

// importBack is esc: one step back, and on the first step the way out, asking first once a file name is
// typed. Nothing is written before F2 on the preview; after the write esc answers the questions with no.
func (m *Model) importBack() tea.Cmd {
	e := m.imp
	m.clearMessages()
	switch e.step {
	case importFile:
		if e.path != "" {
			m.askLeave(false)
			return nil
		}
		m.cancelImport()
	case importPassphrase:
		m.askImportFile()
	case importMode:
		if e.encrypted {
			m.askImportPassphrase()
		} else {
			m.askImportFile()
		}
	case importPreview:
		e.plan, e.lines = nil, nil
		e.step = importMode
	case importResult:
		m.importNext()
	case importApprove:
		m.declineImportApproval()
	case importDelete:
		m.deleteImportSource(false)
	}
	return nil
}

// importFileAsk is the dialog of the file the import reads, with the files and directories that complete it;
// F2 goes on like enter.
func (m *Model) importFileAsk() ask {
	return ask{title: tImportFileTitle, question: tr(tImportFileHint), input: true, value: m.imp.path,
		suggest: projectpath.Files, saveEnters: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{save} or {enter} next")},
			{Action: actSave, Label: hintLabelID("{save} or {enter} next")},
			{Action: actBack, Label: hintLabelID("{back} cancel, nothing imported")}}}
}

// answerImportFile reads the typed file to learn what it needs; no answer acts while it is read.
func (m *Model) answerImportFile(act action) tea.Cmd {
	e := m.imp
	if e.working != "" {
		return nil
	}
	switch act {
	case actBack:
		return m.importBack()
	case actEnter, actSave:
	default:
		return nil
	}
	m.clearMessages()
	path := strings.TrimSpace(e.path)
	if path == "" {
		m.fail = tr(tImportNameFile)
		return nil
	}
	e.path = absolutePath(path)
	return m.planImport(manage.ImportModeCreate, planProbe)
}

// importPassphraseAsk is the masked dialog of the export passphrase of an encrypted file; F2 goes on like
// enter.
func (m *Model) importPassphraseAsk() ask {
	return ask{title: tExportPassTitle, question: tr(tImportPassHint), input: true, masked: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{save} or {enter} ok")},
			{Action: actSave, Label: hintLabelID("{save} or {enter} ok")},
			{Action: actBack, Label: hintLabelID("{back} back, nothing imported")}}}
}

// answerImportPassphrase takes the export passphrase and reads the file with it; no answer acts while the
// file is read.
func (m *Model) answerImportPassphrase(act action) tea.Cmd {
	e := m.imp
	if e.working != "" {
		return nil
	}
	switch act {
	case actBack:
		return m.importBack()
	case actEnter, actSave:
	default:
		return nil
	}
	typed := m.takeInput()
	m.clearMessages()
	if typed == "" {
		m.fail = tr(tExportPassEmpty)
		return nil
	}
	e.passphrase = typed
	m.redactor.Add(typed)
	return m.planImport(manage.ImportModeCreate, planProbe)
}

func (m *Model) updateImportMode(key tea.KeyPressMsg) tea.Cmd {
	e := m.imp
	switch {
	case keyIs(key, actUp):
		e.modeCursor = wrap(e.modeCursor-1, len(importModeRows))
	case keyIs(key, actDown):
		e.modeCursor = wrap(e.modeCursor+1, len(importModeRows))
	case keyIs(key, actEnter):
		m.clearMessages()
		return m.planImport(importModeRows[e.modeCursor].mode, planFinal)
	}
	return nil
}

// planImport makes the plan as a command: an encrypted file is opened with scrypt, which must not block the
// event loop. Nothing is written.
func (m *Model) planImport(mode manage.ImportMode, stage importPlanStage) tea.Cmd {
	e := m.imp
	e.working = "reading"
	m.busy = tr(tBusyReadingImport)
	src, passphrase, svc, secrets := manage.ImportSource{Path: e.path, Text: e.text}, e.passphrase, m.svc, m.secrets
	return func() tea.Msg {
		ask := func(string) (string, error) {
			if passphrase == "" {
				return "", errImportNeedsPassphrase
			}
			return passphrase, nil
		}
		plan, err := svc.PlanImportFile(src, mode, ask)
		msg := importPlannedMsg{plan: plan, err: err, stage: stage}
		if err == nil && stage == planFinal && len(plan.SecretRoles) > 0 {
			msg.keyringErr = secrets.StoreReady(context.Background())
		}
		return msg
	}
}

func (m *Model) handleImportPlanned(msg importPlannedMsg) tea.Cmd {
	m.busy = ""
	e := m.imp
	if e == nil {
		return nil
	}
	e.working = ""
	var exists *manage.ImportExistsError
	existsErr := errors.As(msg.err, &exists)
	switch {
	case msg.stage == planFinal && msg.err == nil:
		m.showImportPreview(msg.plan, msg.keyringErr)
	case errors.Is(msg.err, errImportNeedsPassphrase):
		e.encrypted = true
		m.askImportPassphrase()
	case msg.stage == planProbe && (msg.err == nil || existsErr):
		// Readable; the mode decides the rest.
		e.step = importMode
	case e.step == importPassphrase:
		// Mostly a wrong passphrase, which the core words; the file was not read, so nothing changed.
		e.passphrase = ""
		m.askImportPassphrase()
		m.fail = tr(tImportNothingChanged, m.redactor.Apply(msg.err.Error()))
	default:
		if msg.stage == planProbe {
			// The text cannot be read. A refusal of the chosen mode keeps it for the next choice.
			e.text = ""
		}
		m.fail = m.redactor.Apply(msg.err.Error())
	}
	return nil
}

// importPlanLines are the preview, one line each, in the order of 'qconnect config import'. A line that starts
// with "warning" is drawn as one. They name credentials and roles, never a value.
func (m *Model) importPlanLines(plan *manage.ImportPlan, store string, overSSH bool) []string {
	apply := m.redactor.Apply
	names := func(list []string) string { return apply(strings.Join(list, ", ")) }
	lines := []string{m.importSourceLine(plan), tr(tImLineMode, string(plan.Mode))}
	for _, e := range plan.Entries {
		line := fmt.Sprintf("%-8s  %s %s", e.Action, e.Section, apply(e.Name))
		if e.ID != "" {
			line += " (id " + e.ID
			switch {
			case e.NewID && e.Action == manage.ImportActionReplace:
				line += tr(tImEntryKept)
			case e.NewID:
				line += tr(tImEntryNew)
			}
			line += ")"
		}
		lines = append(lines, line)
		lines = append(lines, append(m.importAddressLines(plan, e), m.importEntryNotes(e)...)...)
	}
	if len(plan.CredentialsWithoutSecret) > 0 {
		lines = append(lines, tr(tImLineWithoutSecret, names(plan.CredentialsWithoutSecret)))
	}
	if len(plan.CredentialsKeepSecret) > 0 {
		lines = append(lines, tr(tImLineKeeps, names(plan.CredentialsKeepSecret)))
	}
	lines = append(lines, m.importStoredSecretLines(plan)...)
	if len(plan.SecretRoles) > 0 {
		for _, name := range slices.Sorted(maps.Keys(plan.SecretRoles)) {
			lines = append(lines, tr(tImLineSecretRoles, apply(name), names(plan.SecretRoles[name])))
		}
		if plan.SourceEncrypted {
			lines = append(lines, tr(tImLineSecretsEnc, storeText(store)))
		} else {
			lines = append(lines, tr(tImLineWarnPlain, storeText(store)))
		}
		if overSSH {
			lines = append(lines, tr(tImLineWarnSSH))
		}
	}
	created, replaced, skipped := plan.Count()
	lines = append(lines, tr(tImLineTotal, created, replaced, skipped))
	if created+replaced == 0 {
		lines = append(lines, tr(tImportNothing))
	}
	return lines
}

// beginImportWrite runs after the admin check of the preview's F2. A vault that would get its very first
// secret asks for a passphrase first, in the dialog every other first secret uses, and esc leaves the preview as it was.
func (m *Model) beginImportWrite(proof manage.AdminProof) tea.Cmd {
	e := m.imp
	if e == nil || e.plan == nil || e.working != "" {
		return nil
	}
	if created, replaced, _ := e.plan.Count(); created+replaced == 0 {
		m.fail = tr(tImportNothing)
		return nil
	}
	if e.hasSecrets && e.store == config.CredentialTypeVault {
		if m.vaultUnencrypted() {
			return m.withVaultPassphrase(func() tea.Cmd { return m.beginImportWrite(proof) })
		}
		offerNeeded, err := manage.NeedsPassphraseOffer(m.secrets.Vault())
		if err != nil {
			m.fail = m.redactor.Apply(err.Error())
			return nil
		}
		if offerNeeded {
			m.openVaultOfferFor(
				tVaultOfferTitle,
				vaultFirstSecretHint(),
				true,
				func(offer func(string) (string, error)) tea.Cmd {
					m.screen = screenTransfer
					return m.runImport(proof, offer)
				},
				func() tea.Cmd { m.screen = screenTransfer; m.say(tr(tCancelled)); return nil },
			)
			return nil
		}
	}
	return m.runImport(proof, nil)
}

// runImport writes the plan as a command: the secrets may reach the vault, whose first one does the
// passphrase work. The approvals the vault holds open are read in the same command.
func (m *Model) runImport(proof manage.AdminProof, offer func(string) (string, error)) tea.Cmd {
	e := m.imp
	if e == nil || e.plan == nil || e.working != "" {
		return nil
	}
	e.working = "writing"
	m.busy = tr(tBusyWritingImport)
	m.vaultBusy = e.hasSecrets && e.store == config.CredentialTypeVault
	plan, svc, store := e.plan, m.svc, e.store
	return func() tea.Msg {
		res, err := svc.ApplyImportWith(proof, plan, manage.ImportOptions{SecretStore: store, Offer: offer})
		msg := importDoneMsg{proof: proof, res: res, err: err}
		if err == nil && len(res.Connections)+len(res.UsedBy) > 0 {
			msg.report = svc.ApproveImport(context.Background(), proof, res, manage.ApprovalNone)
			msg.reported = true
		}
		return msg
	}
}

func (m *Model) handleImportDone(msg importDoneMsg) tea.Cmd {
	m.busy, m.vaultBusy = "", false
	e := m.imp
	if e == nil {
		return nil
	}
	e.working = ""
	if msg.err != nil {
		if errors.Is(msg.err, config.ErrConflict) {
			if err := m.reloadConfig(); err != nil {
				m.rev = staleRevision
			}
			e.plan, e.lines = nil, nil
			e.step = importMode
			m.fail = tr(tImportConflict, m.redactor.Apply(msg.err.Error()))
			return nil
		}
		m.fail = m.redactor.Apply(msg.err.Error())
		return nil
	}
	if err := m.reloadConfig(); err != nil {
		m.rev = staleRevision
	}
	plan := e.plan
	e.plan = nil
	e.res, e.report = msg.res, msg.report
	e.view.reset()
	e.lines = m.importResultLines(plan, msg.res)
	if msg.reported {
		if approvable := msg.report.Approvable(); len(approvable) > 0 {
			for _, o := range approvable {
				e.toApprove = append(e.toApprove, tr(tImportToApprove, m.redactor.Apply(o.Connection), m.redactor.Apply(openReasonText(o.Reason))))
			}
			e.pendingApprove, e.proof = true, msg.proof
		} else {
			e.lines = append(e.lines, m.importApprovalLines(msg.res, msg.report, false)...)
		}
	}
	e.pendingDelete = e.hasSecrets && !e.sourceEncrypted && e.text == ""
	e.step = importResult
	m.clearMessages()
	return nil
}

// importResultLines are what the write did, in the order of 'qconnect config import'.
func (m *Model) importResultLines(plan *manage.ImportPlan, res manage.ImportResult) []string {
	apply := m.redactor.Apply
	names := func(list []string) string { return apply(strings.Join(list, ", ")) }
	lines := []string{tr(tImLineResult, res.Created, res.Replaced, res.Skipped)}
	if locked := res.Locked(); len(locked) > 0 {
		lines = append(lines, tr(tImLineFaulty, names(locked)))
	}
	if res.SecretStore != "" {
		lines = append(lines, tr(tImLineWritten, storeText(res.SecretStore),
			names(slices.Sorted(maps.Keys(plan.SecretRoles)))))
	}
	if len(res.Withdrawn) > 0 {
		lines = append(lines, tr(tImLineWithdrawn, names(res.Withdrawn)))
	}
	if len(plan.CredentialsWithoutSecret) > 0 {
		lines = append(lines, tr(tImLineNext, names(plan.CredentialsWithoutSecret)))
	}
	for _, w := range res.Warnings {
		lines = append(lines, tr(tExLineWarning, apply(w)))
	}
	return lines
}

// importApprovalLines say what approving did or why it did not, in the order of 'qconnect config import'.
// asked is true once the question was answered.
func (m *Model) importApprovalLines(res manage.ImportResult, report manage.ImportApproval, asked bool) []string {
	apply := m.redactor.Apply
	var lines []string
	if report.Err != nil {
		lines = append(lines, tr(tImLineCheckFailed, apply(report.Err.Error())))
	}
	switch {
	case report.VaultUnencrypted:
		lines = append(lines, tr(tImLineUnencrypted))
	case report.VaultLocked:
		lines = append(lines, tr(tImLineLocked))
	}
	required, _, err := manage.AdminRequired(m.secrets.Vault())
	encrypted := err == nil && required
	if len(res.Connections) > 0 && report.Err == nil && len(report.Open) == 0 && len(report.Approved) == 0 &&
		!report.VaultUnencrypted && !report.VaultLocked && !encrypted {
		lines = append(lines, tr(tImLineUsual))
	}
	if len(report.Approved) > 0 {
		lines = append(lines, tr(tImLineApproved, apply(strings.Join(report.Approved, ", "))))
	}
	for _, o := range report.Open {
		who := tr(tImWhoImported)
		if !o.Imported {
			who = tr(tImWhoChanged)
		}
		lines = append(lines, tr(tImLineOpen, who, apply(o.Connection), apply(openReasonText(o.Reason))))
	}
	if len(report.Open) > 0 {
		hint := tr(tImHintApprove)
		if asked {
			hint = tr(tImHintNothingElse)
		}
		lines = append(lines, tr(tImLineHint, hint))
	}
	return lines
}

// importNext goes to the next question after the result, or ends the import when none is left.
func (m *Model) importNext() {
	e := m.imp
	m.clearMessages()
	e.view.reset()
	switch {
	case e.pendingApprove:
		e.pendingApprove = false
		e.step = importApprove
	case e.pendingDelete:
		e.pendingDelete = false
		e.step = importDelete
	default:
		res := e.res
		m.closeImport()
		m.done(tr(tImported, res.Created, res.Replaced, res.Skipped))
	}
}

// runImportApprove approves the imported connections as a command: it writes to the vault and hands the
// approvals to a running vault process.
func (m *Model) runImportApprove() tea.Cmd {
	e := m.imp
	e.working = "writing"
	m.busy = tr(tBusyApprovingImport)
	m.vaultBusy = true
	res, svc, proof := e.res, m.svc, e.proof
	e.proof = manage.AdminProof{}
	return func() tea.Msg {
		return importApprovedMsg{report: svc.ApproveImport(context.Background(), proof, res, manage.ApprovalDirectOnly)}
	}
}

func (m *Model) handleImportApproved(msg importApprovedMsg) tea.Cmd {
	m.busy, m.vaultBusy = "", false
	e := m.imp
	if e == nil {
		return nil
	}
	e.working = ""
	e.report = msg.report
	e.lines = append(e.lines, m.importApprovalLines(e.res, msg.report, true)...)
	e.toApprove = nil
	e.view.reset()
	e.step = importResult
	return nil
}

// declineImportApproval leaves the imported connections open, as the answer n does.
func (m *Model) declineImportApproval() {
	e := m.imp
	m.clearMessages()
	e.lines = append(e.lines, m.importApprovalLines(e.res, e.report, true)...)
	e.toApprove, e.proof = nil, manage.AdminProof{}
	e.view.reset()
	e.step = importResult
}

// deleteImportSource answers the question about the file with plain-text secrets: only an explicit y deletes.
func (m *Model) deleteImportSource(remove bool) {
	e := m.imp
	m.clearMessages()
	shown := m.redactor.Apply(e.path)
	switch {
	case !remove:
		e.lines = append(e.lines, tr(tImLineKept, shown))
	default:
		if err := os.Remove(e.path); err != nil {
			e.lines = append(e.lines, tr(tImLineDeleteFailed, shown, m.redactor.Apply(err.Error())))
		} else {
			e.lines = append(e.lines, tr(tImLineDeleted, shown))
		}
	}
	e.view.reset()
	e.step = importResult
}

// importView draws the step the import is at.
func (m *Model) importView() string {
	e := m.imp
	if e == nil {
		return ""
	}
	switch e.step {
	case importFile, importPassphrase:
		// Its dialog stands over the screen the import was started from.
		return ""
	case importMode:
		p := m.dialogPanelOf()
		var b strings.Builder
		modeHead := p.top(tr(tImportModeTitle), "") + p.blank()
		b.WriteString(modeHead)
		m.hitRows(m.hitTop(modeHead), m.usable(0), 0, len(importModeRows), func(int) string { return "" }, func(i int) tea.Cmd {
			if m.screen != screenTransfer || m.imp != e || e.step != importMode {
				return nil
			}
			e.modeCursor = i
			return m.press(tea.KeyPressMsg{Code: tea.KeyEnter})
		})
		for i, row := range importModeRows {
			b.WriteString(p.tableRow(i == e.modeCursor, truncateCells(tr(row.text), p.cells())) + "\n")
		}
		b.WriteString(p.blank() + p.hint(tr(tImportModeNote)) + p.bottom())
		return b.String() + m.importKeys(keysImportMode) + m.notes()
	}
	question, lines := "", e.lines
	switch e.step {
	case importPreview:
		return m.importPreviewView()
	case importApprove:
		question = tr(tImportApproveQuestion)
		lines = append(slices.Clone(lines), e.toApprove...)
	case importDelete:
		question = tr(tImportDeleteQuestion, m.redactor.Apply(e.path))
	}
	return m.linesView(tr(tImportWrittenTitle), question, m.importKeyText(), lines, &e.view, true)
}

// importKeyText is the key text of the step the import is at.
func (m *Model) importKeyText() string {
	e := m.imp
	if e == nil {
		return ""
	}
	switch {
	case e.step == importFile || e.step == importPassphrase:
		// The dialog names its keys.
		return ""
	case e.working != "":
		return workingWait(e.working)
	case e.step == importMode:
		return keysImportMode
	case e.step == importPreview:
		if e.plan != nil {
			if created, replaced, _ := e.plan.Count(); created+replaced == 0 {
				return keysImportNothing
			}
		}
		if e.hasSecrets {
			return keysImportPreviewStore
		}
	case e.step == importResult:
		if e.pendingApprove || e.pendingDelete {
			return keysImportNext
		}
		return keysTransferDone
	case e.step == importApprove:
		return keysImportApprove
	case e.step == importDelete:
		return keysImportDelete
	}
	return keysTransferPreview
}

// importDialogKeys is the key line of a dialog, or the wait while the import works.
func (m *Model) importDialogKeys(keys string) string {
	if m.imp != nil && m.imp.working != "" {
		return workingWait(m.imp.working)
	}
	return keys
}

// openReasonText words the reason the core gives for an open connection (manage.StaysOpenReason, in English)
// the way the Approvals section words it.
func openReasonText(reason string) string {
	for _, id := range []textID{tApprovalNew, tApprovalNewCerts, tApprovalUnnamed} {
		if reason == textEN[id] {
			return tr(id)
		}
	}
	if fields, ok := strings.CutSuffix(reason, " changed"); ok {
		return tr(tApprovalChanged, fields)
	}
	return reason
}

// workingWait is the key line while the import reads or writes.
func workingWait(working string) string {
	if working == "reading" {
		return tr(tWorkReadingWait)
	}
	return tr(tWorkWritingWait)
}

// storeText names a secret store of the core ("vault", "keyring") in the editor's language.
func storeText(store string) string {
	switch store {
	case config.CredentialTypeVault:
		return tr(tStoreVault)
	case config.CredentialTypeKeyring:
		return tr(tStoreKeyring)
	}
	return store
}

// importKeys is the footer of a step that has no lines to scroll.
func (m *Model) importKeys(keys string) string {
	return m.keyHint(m.importDialogKeys(keys))
}

// importLeaveAsk is the leave question over an unfinished import.
func (m *Model) importLeaveAsk() ask {
	save := "{save} next step"
	if m.imp != nil && m.imp.step == importPreview {
		save = "{save} write"
	}
	title, discard, why := tr(tImportLeaveTitle), "{discard} discard", tr(tImportLeaveWhy)
	if m.leaveQuit {
		title, discard, why = tr(tImportQuitTitle), "{discard} discard and quit", tr(tTransferQuitWhy)
	}
	return m.leaveQuestion(title, why, tr(tImportLeaveWarn), tr(tTransferNothingWritten), save, discard)
}
