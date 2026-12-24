package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Rows of the Approvals detail screen and the note of an automatic approval: the parts of the section that
// read no approval themselves.

// approvalRow is one line of the Approvals detail screen: text as plain words, and, split for drawing, the
// label of its field and the value behind it. item rows are the entries of a list change, drawn under the
// field they belong to; tone marks what an entry does to the scope: '+' asks for it, '-' drops it, 'k' keeps it.
type approvalRow struct {
	text         string
	label, value string
	item         bool
	tone         byte
}

// fieldRow is the row of a field with its value.
func fieldRow(label, value string) approvalRow {
	return approvalRow{text: fmt.Sprintf("%-11s %s", label, value), label: label, value: value}
}

// itemRow is an entry under its field.
func itemRow(text string, tone byte) approvalRow {
	return approvalRow{text: text, value: text, item: true, tone: tone}
}

func approvalList(values []string) string {
	if len(values) == 0 {
		return tr(tApprovalNone)
	}
	return strings.Join(values, " ")
}

func approvalTools(values []string) string {
	if values == nil {
		return tr(tApprovalEveryTool)
	}
	return approvalList(values)
}

// labelEntries applies label to every space-separated word of a tools text, which holds entries and, for a
// selection by effect, a sentence whose words are no prefix and stay as they are.
func labelEntries(text string, label func(string) string) string {
	if !strings.Contains(text, "*") {
		return text
	}
	words := strings.Fields(text)
	for i, w := range words {
		words[i] = label(w)
	}
	return strings.Join(words, " ")
}

// approvalSweepMsg carries the outcome of autoApprove or revokeApproval back into the event loop: both run
// asynchronously, like every other write this editor sends to the vault (see runVaultActionField,
// writeVaultSecret), as the automatic side effect of a save or delete that already succeeded on its own.
// Neither ever sets m.fail; see their own comments for why.
type approvalSweepMsg struct {
	approvalSweep
	// next runs once the note is shown, nil for nothing.
	next func() tea.Cmd
}

// autoApprove approves, in an encrypted and unlocked vault only, what the core decides a managing action
// that just succeeded opened (manage.ApprovalSweepNewlyOpened): the connections newly open compared with
// before. direct, a connection saved directly by name in its own form or created by the guided setup, stays
// open when it was open before or reads the vault for the first time; the status then names the Approvals section as the way to review and release
// it. Nothing runs when before has nothing to compare with (see manage.SnapshotApprovals). A failure to
// approve never undoes the action that already succeeded; it is reported as a warning beside what was said
// once the write lands, and never carries a secret value.
//
// A certificate the person agreed to in this window counts for direct (see manage.Service.Agree).
func (m *Model) autoApprove(before manage.ApprovalSnapshot, direct string) tea.Cmd {
	svc, v, cfg := m.svc, m.secrets.Vault(), m.cfg
	return m.sweep(before, func() manage.ApprovalResult {
		return svc.ApproveSaved(context.Background(), v, before, cfg, direct)
	})
}

// sweep runs approve, the approval after a change, as a command, or nothing where before has nothing to
// compare with.
func (m *Model) sweep(before manage.ApprovalSnapshot, approve func() manage.ApprovalResult) tea.Cmd {
	if !before.Valid() || m.secrets.Vault() == nil {
		return nil
	}
	redactor := m.redactor
	m.vaultBusy = true
	m.writes++
	m.busy = tr(tBusyApprovalCheck)
	return func() tea.Msg {
		return approvalSweepMsg{approvalSweep: approvalNote(approve(), redactor)}
	}
}

// approvalSweep is what such a sweep says: note joins what was said last, "" for nothing, and open tells that
// the person still has to act on it.
type approvalSweep struct {
	note string
	open bool
}

func (m *Model) addSweep(s approvalSweep) {
	switch {
	case s.note == "":
	case s.open:
		m.addWarned(s.note)
	default:
		m.addSaid(s.note)
	}
}

// approvalNote words what an approval after a change did, to join what the change reported: "" when
// nothing is worth saying, otherwise a part that starts with "; ". It names no secret value.
func approvalNote(res manage.ApprovalResult, redactor *redact.Redactor) approvalSweep {
	if res.CheckErr != nil {
		return approvalSweep{}
	}
	note := ""
	if res.StayedOpen != "" && res.ForwardChanged {
		// A release of payload secrets is a decision of its own, never approved in passing.
		note = tr(tApprovalForwardOpen, res.StayedOpen, sectionApprovals.ref())
	} else if res.StayedOpen != "" && res.FirstVaultRead {
		note = tr(tApprovalFirstVaultRead, res.StayedOpen, sectionApprovals.ref())
	} else if res.StayedOpen != "" && !slices.Contains(res.CertificatesOpen, res.StayedOpen) {
		note = tr(tApprovalOutsideOpen, res.StayedOpen, sectionApprovals.ref())
	}
	if len(res.CertificatesOpen) > 0 {
		note += tr(tApprovalCertsOpen, strings.Join(res.CertificatesOpen, ", "), sectionApprovals.ref())
	}
	if len(res.SecretStored) > 0 {
		note += tr(tApprovalSecretOpen, len(res.SecretStored), sectionApprovals.ref())
	}
	switch {
	case res.ApproveErr != nil:
		return approvalSweep{note + tr(tNoteApproveFailed, redactor.Apply(res.ApproveErr.Error())), true}
	case res.Warning != "":
		return approvalSweep{note + tr(tNoteWarning, res.Warning), true}
	case len(res.Approved) > 0:
		return approvalSweep{note + tr(tNoteApproved, len(res.Approved), strings.Join(res.Approved, ", ")), note != ""}
	}
	return approvalSweep{note, note != ""}
}
