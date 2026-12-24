package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// The two steps of a rename that reach the secret stores, the dry run and the write, run as commands: a
// keyring waiting to be unlocked must not freeze the editor. Until the answer arrives, m.renaming blocks
// every other managing action (see requireAdmin).

// renameAnswer is what a rename command sends back into the event loop.
type renameAnswer interface{ apply(*Model) tea.Cmd }

// renamePlannedMsg is the dry run's answer, with where it was asked from.
type renamePlannedMsg struct {
	state *renameState
	err   error

	screen   screen
	section  section
	form     string
	row      *field
	findings *findingsState
}

// left reports whether what the dry run was asked from is gone or was changed since.
func (msg renamePlannedMsg) left(m *Model) bool {
	switch {
	case m.screen != msg.screen || m.section != msg.section:
		return true
	case msg.screen == screenFindings:
		return m.findings != msg.findings
	}
	return len(m.fields) == 0 || &m.fields[0] != msg.row || m.formState() != msg.form
}

// planRename runs plan as a command and shows its result on the rename screen. state holds everything but the
// plan.
func (m *Model) planRename(state *renameState, plan func() (*manage.RenamePlan, error)) tea.Cmd {
	msg := renamePlannedMsg{state: state, screen: m.screen, section: m.section, findings: m.findings}
	if m.screen == screenForm && len(m.fields) > 0 {
		msg.form, msg.row = m.formState(), &m.fields[0]
	}
	m.renaming, m.vaultBusy = true, true
	m.busy = tr(tBusyPlanningRename)
	return func() tea.Msg {
		msg.state.plan, msg.err = plan()
		return msg
	}
}

// apply shows the dry run, unless nobody waits for it any more.
func (msg renamePlannedMsg) apply(m *Model) tea.Cmd {
	m.renaming, m.vaultBusy, m.busy = false, false, ""
	switch {
	case msg.left(m):
	case msg.err != nil:
		m.fail = m.redactor.Apply(msg.err.Error())
	default:
		m.rename, m.screen = msg.state, screenRename
	}
	return nil
}

// renamedMsg is the outcome of carrying out a confirmed plan.
type renamedMsg struct {
	// proof is that of the confirmation; a rename asked from a form saves the rest of it with it.
	proof manage.AdminProof
	state *renameState
	res   manage.RenameResult
	err   error
}

// runRename carries out the confirmed plan. The core refuses it when the configuration changed since the dry
// run. The dry run stays on screen until the answer, unless the person leaves it.
func (m *Model) runRename(proof manage.AdminProof) tea.Cmd {
	if work := m.updateBlocker(); work != "" {
		m.say(tr(tChangeWait, work))
		return nil
	}
	r, svc := m.rename, m.svc
	m.clearMessages()
	m.renaming, m.vaultBusy = true, true
	m.writes++
	m.busy = tr(tBusyRenaming, m.redactor.Apply(r.plan.Old), m.redactor.Apply(r.plan.New))
	if r.plan.Revert {
		m.busy = tr(tBusyRenaming, m.redactor.Apply(r.plan.New), m.redactor.Apply(r.plan.Old))
	}
	return func() tea.Msg {
		res, err := svc.Rename(context.Background(), proof, r.plan)
		return renamedMsg{proof: proof, state: r, res: res, err: err}
	}
}

// apply takes over the outcome. Where the dry run was left meanwhile, the loaded state follows and the screen
// stays.
func (msg renamedMsg) apply(m *Model) tea.Cmd {
	m.renaming, m.vaultBusy = false, false
	if m.writes > 0 {
		m.writes--
	}
	if m.writes == 0 {
		m.busy = ""
	}
	r := msg.state
	waiting := m.screen == screenRename && m.rename == r
	if waiting {
		m.rename, m.screen = nil, screenList
		if r.back == screenForm {
			m.screen = screenForm
		}
	}
	if msg.err != nil {
		if !m.conflicted(msg.err) {
			m.fail = m.redactor.Apply(msg.err.Error())
		}
		return nil
	}
	if err := m.reloadConfig(); err != nil {
		m.rev = staleRevision
		m.fail = m.redactor.Apply(err.Error())
		if waiting && r.back == screenForm {
			return m.showList()
		}
		return nil
	}
	if waiting {
		return m.finishRename(msg.proof, r, msg.res)
	}
	m.sayRenamed(r, msg.res)
	m.retargetForm(r)
	if m.screen == screenList && m.section == sectionCredentials {
		return m.refreshSources(m.keyringQueries())
	}
	return nil
}

// renamedName is the name the entry has once r is carried out.
func renamedName(r *renameState) string {
	if r.plan.Revert {
		return r.plan.Old
	}
	return r.plan.New
}

// retargetForm points a form still open on the old name at the new one, so that saving it finds its entry.
func (m *Model) retargetForm(r *renameState) {
	name := renamedName(r)
	if m.editing != r.old || m.renameKind() != r.kind || len(m.fields) == 0 || name == r.old {
		return
	}
	m.editing = name
	row := m.entryKey()
	m.renamePristine(row.label, name)
	if row.value() == r.old {
		for i := range m.fields {
			if m.fields[i].label == row.label {
				m.fields[i].text = name
			}
		}
	}
}

// finishRename shows the result where the rename was asked from. Asked from a form, it then saves the other
// changes of that form under the new name.
func (m *Model) finishRename(proof manage.AdminProof, r *renameState, res manage.RenameResult) tea.Cmd {
	name := renamedName(r)
	if r.back != screenForm || !r.rest {
		cmd := m.returnToList(name)
		m.sayRenamed(r, res)
		return cmd
	}
	// The form is the entry under its new name now; its other rows are saved against it.
	m.editing = name
	label := m.entryKey().label
	m.renamePristine(label, name)
	var cmd tea.Cmd
	if m.isPayloadForm() {
		cmd = m.savePayload(proof)
		if m.fail != "" || m.payloadSaving {
			m.sayRenamed(r, res)
		}
		return cmd
	}
	cmd = m.save(proof, name, r.consent)
	switch saved, warned := m.said(), m.warning != ""; {
	case m.fail != "":
		// The rename stands even though the rest was refused.
		m.sayRenamed(r, res)
	case saved != "":
		m.sayRenamed(r, res)
		m.addSaid("; " + saved)
		if warned {
			m.addWarned("")
		}
	}
	return cmd
}

// sayRenamed says what a rename did. A result that leaves the person something to do stays.
func (m *Model) sayRenamed(r *renameState, res manage.RenameResult) {
	m.done(m.renameResult(r.plan, res))
	if len(res.Warnings) > 0 || len(res.EnvVars) > 0 {
		m.addWarned("")
	}
}
