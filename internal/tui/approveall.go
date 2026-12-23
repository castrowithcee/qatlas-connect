package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Texts of the new addresses in the bulk approval question.
const (
	tApproveAllAddress            textID = "ApproveAllAddress"
	tApproveAllAddressBefore      textID = "ApproveAllAddressBefore"
	tApproveAllPurposeBefore      textID = "ApproveAllPurposeBefore"
	tApproveAllAddressCredentials textID = "ApproveAllAddressCredentials"
	tApproveAllMoved              textID = "ApproveAllMoved"
)

func init() {
	for id, texts := range map[textID][2]string{
		tApproveAllAddress: {"new address %s, gets secrets from: %s",
			"neue Adresse %s, erhält Secrets von: %s"},
		tApproveAllAddressBefore: {" (before: %s)", " (vorher: %s)"},
		tApproveAllPurposeBefore: {" (%s before: %s)", " (%s vorher: %s)"},
		tApproveAllAddressCredentials: {" (changed credentials in the address)",
			" (geänderte Zugangsdaten in der Adresse)"},
		tApproveAllMoved: {"The open approvals changed after the question. Nothing was approved. Check the list and approve again",
			"Die offenen Freigaben haben sich nach der Frage geändert. Nichts wurde freigegeben. Liste prüfen und erneut freigeben"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

// openApproveAll asks before the bulk approval. The question keeps what it read, so that its yes covers
// exactly what stood there.
func (m *Model) openApproveAll() {
	m.clearMessages()
	shown, err := manage.ReadOpenApprovals(m.cfg, m.secrets.Vault())
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return
	}
	m.approveAllShown, m.approveAllConfirm, m.screen = shown, true, screenConfirm
}

// approveAllAsk is the Approvals bulk-approval confirmation, with the count of what it would approve, every
// address a secret would newly go to, every unconfirmed certificate and, where there is one, the count of the
// stale approvals it would also remove (see approveAll).
func (m *Model) approveAllAsk() ask {
	shown := m.approveAllShown
	q := ask{
		title:       tAskApproveAll,
		question:    tr(tApproveAllTitle, len(shown.Report.Open)),
		consequence: tr(tApproveAllConsequence),
		answers:     yesNo("{yes} approve all", "{no}/{back} cancel"),
		keep:        actNo,
	}
	for _, address := range shown.Addresses {
		q.details = append(q.details, kittui.DialogLine{Prefix: "* ", Text: m.safeText(newAddressSentence(address))})
	}
	for _, c := range shown.Report.Open {
		if c.UnconfirmedCertificates {
			q.details = append(q.details, kittui.DialogLine{Prefix: "* ",
				Text: m.safeText(c.Connection + ": " + certificateSentence(c))})
		}
	}
	if stale := shown.Report.RevocableStale(); len(stale) > 0 {
		q.details = append(q.details, kittui.DialogLine{Text: tr(tApproveAllStale, len(stale))})
	}
	if n := len(shown.Report.HandRenames); n > 0 {
		q.details = append(q.details, kittui.DialogLine{Text: tr(tApproveAllHand, n)})
	}
	return q
}

// newAddressSentence names a new address and its connections, each with the address it had before.
func newAddressSentence(address manage.NewAddress) string {
	names := make([]string, len(address.Connections))
	for i, connection := range address.Connections {
		names[i] = connection.Name
		for _, change := range connection.Changes {
			switch {
			case change.CredentialsChanged:
				names[i] += tr(tApproveAllAddressCredentials)
			case change.Purpose != "":
				names[i] += tr(tApproveAllPurposeBefore, change.Purpose, change.Before)
			default:
				names[i] += tr(tApproveAllAddressBefore, change.Before)
			}
		}
	}
	return tr(tApproveAllAddress, address.Address, strings.Join(names, ", "))
}

// approveAll approves every connection the question showed, and, like 'qconnect vault approve' with no
// --connection, also removes every stale approval: one left over from a connection that was deleted or
// renamed outside a delete this editor itself ran, which already revokes it on its own (see revokeApproval).
// An approval of a rename made by hand stays, so that adopting the rename still finds it (see
// approval.Report.RevocableStale). Where the file or the vault no longer matches shown, it approves nothing.
func (m *Model) approveAll(shown manage.OpenApprovals) func() tea.Cmd {
	return func() tea.Cmd {
		if m.vaultBusy {
			m.status = tr(tVaultWriteBusy)
			return nil
		}
		v := m.secrets.Vault()
		if v == nil {
			m.fail = tr(tVaultNone)
			return nil
		}
		cfg, svc, base := m.cfg, m.svc, m.rev
		m.vaultBusy = true
		m.writes++
		m.busy = tr(tBusyApprovingAll)
		return func() tea.Msg {
			if changedSince(svc, base) {
				return approvalActionMsg{changed: true}
			}
			approved, staleRemoved, warning, err := shown.Approve(context.Background(), cfg, v)
			return approvalActionMsg{approved: approved, staleRemoved: staleRemoved, warning: warning, err: err,
				changed: err == nil && changedSince(svc, base)}
		}
	}
}
