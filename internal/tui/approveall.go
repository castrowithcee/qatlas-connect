package tui

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// Texts of the new addresses in the bulk approval question.
const (
	tApproveAllAddress            textID = "ApproveAllAddress"
	tApproveAllAddressBefore      textID = "ApproveAllAddressBefore"
	tApproveAllAddressCredentials textID = "ApproveAllAddressCredentials"
	tApproveAllMoved              textID = "ApproveAllMoved"
)

func init() {
	for id, texts := range map[textID][2]string{
		tApproveAllAddress: {"new address %s, gets secrets from: %s",
			"neue Adresse %s, erhält Secrets von: %s"},
		tApproveAllAddressBefore: {"%s (before: %s)", "%s (vorher: %s)"},
		tApproveAllAddressCredentials: {"%s (changed credentials in the address)",
			"%s (geänderte Zugangsdaten in der Adresse)"},
		tApproveAllMoved: {"The open approvals changed after the question. Nothing was approved. Check the list and approve again",
			"Die offenen Freigaben haben sich nach der Frage geändert. Nichts wurde freigegeben. Liste prüfen und erneut freigeben"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

// errApproveAllMoved says that the open approvals are no longer those the question showed.
var errApproveAllMoved = errors.New("the open approvals changed after the question")

// approveAllState is what the bulk approval question shows and its yes covers.
type approveAllState struct {
	report    approval.Report
	addresses []newAddress
}

// newAddress is one address as configured that a person has to confirm (see manage.AsksForAddress), with the
// open changes that would send a secret there. Grouping by the raw address keeps two apart that only look the
// same once masked.
type newAddress struct {
	origin  string
	changes []approval.Change
}

func readApproveAll(cfg *config.Config, v *vault.Vault) (approveAllState, error) {
	approvals, err := v.Approvals()
	if err != nil {
		return approveAllState{}, err
	}
	report, err := approval.Pending(cfg, v)
	if err != nil {
		return approveAllState{}, err
	}
	s := approveAllState{report: report}
	for _, change := range report.Open {
		if !manage.AsksForAddress(approvals, change) {
			continue
		}
		origin := change.After.Origin
		i := slices.IndexFunc(s.addresses, func(a newAddress) bool { return a.origin == origin })
		if i < 0 {
			i = len(s.addresses)
			s.addresses = append(s.addresses, newAddress{origin: origin})
		}
		s.addresses[i].changes = append(s.addresses[i].changes, change)
	}
	return s, nil
}

// covers reports whether a yes to s also answers now: the same connections with the same scopes, and no
// address or removal that s did not show.
func (s approveAllState) covers(now approveAllState) bool {
	sameChange := func(a, b approval.Change) bool {
		return a.Connection == b.Connection && a.UnconfirmedCertificates == b.UnconfirmedCertificates &&
			reflect.DeepEqual(a.After, b.After) && reflect.DeepEqual(a.Fields, b.Fields)
	}
	return slices.EqualFunc(s.report.Open, now.report.Open, sameChange) &&
		slices.EqualFunc(s.addresses, now.addresses, func(a, b newAddress) bool {
			return a.origin == b.origin && slices.EqualFunc(a.changes, b.changes, sameChange)
		}) &&
		slices.Equal(s.report.RevocableStale(), now.report.RevocableStale())
}

// openApproveAll asks before the bulk approval. The question keeps what it read, so that its yes covers
// exactly what stood there.
func (m *Model) openApproveAll() {
	m.clearMessages()
	shown, err := readApproveAll(m.cfg, m.secrets.Vault())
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
		question:    tr(tApproveAllTitle, len(shown.report.Open)),
		consequence: tr(tApproveAllConsequence),
		answers:     yesNo("{yes} approve all", "{no}/{back} cancel"),
		keep:        actNo,
	}
	for _, address := range shown.addresses {
		q.details = append(q.details, kittui.DialogLine{Prefix: "* ", Text: m.safeText(newAddressSentence(address))})
	}
	for _, c := range shown.report.Open {
		if c.UnconfirmedCertificates {
			q.details = append(q.details, kittui.DialogLine{Prefix: "* ",
				Text: m.safeText(c.Connection + ": " + certificateSentence(c))})
		}
	}
	if stale := shown.report.RevocableStale(); len(stale) > 0 {
		q.details = append(q.details, kittui.DialogLine{Text: tr(tApproveAllStale, len(stale))})
	}
	if n := len(shown.report.HandRenames); n > 0 {
		q.details = append(q.details, kittui.DialogLine{Text: tr(tApproveAllHand, n)})
	}
	return q
}

// newAddressSentence names a new address and its connections, each with the address it had before.
func newAddressSentence(address newAddress) string {
	names := make([]string, len(address.changes))
	for i, change := range address.changes {
		names[i] = change.Connection
		for _, field := range change.Fields {
			switch {
			case field.Field != approval.FieldOrigin:
			case field.CredentialsChanged:
				names[i] = tr(tApproveAllAddressCredentials, change.Connection)
			default:
				names[i] = tr(tApproveAllAddressBefore, change.Connection, field.Before)
			}
		}
	}
	return tr(tApproveAllAddress, approval.OriginText(address.origin), strings.Join(names, ", "))
}

// approveAll approves every connection the question showed, and, like 'qconnect vault approve' with no
// --connection, also removes every stale approval: one left over from a connection that was deleted or
// renamed outside a delete this editor itself ran, which already revokes it on its own (see revokeApproval).
// An approval of a rename made by hand stays, so that adopting the rename still finds it (see
// approval.Report.RevocableStale). Where the file or the vault no longer matches shown, it approves nothing.
func (m *Model) approveAll(shown approveAllState) func() tea.Cmd {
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
			msg := approveShown(cfg, v, shown)
			msg.changed = msg.changed || msg.err == nil && changedSince(svc, base)
			return msg
		}
	}
}

func approveShown(cfg *config.Config, v *vault.Vault, shown approveAllState) approvalActionMsg {
	now, err := readApproveAll(cfg, v)
	if err != nil {
		return approvalActionMsg{err: err}
	}
	if !shown.covers(now) {
		return approvalActionMsg{err: errApproveAllMoved}
	}
	var msg approvalActionMsg
	// No name would mean every open connection to approval.Approve.
	if len(now.report.Open) > 0 {
		names := make([]string, len(now.report.Open))
		for i, change := range now.report.Open {
			names[i] = change.Connection
		}
		if msg.approved, msg.warning, err = approval.Approve(context.Background(), cfg, v, names); err != nil {
			return approvalActionMsg{err: err}
		}
	}
	if stale := now.report.RevocableStale(); len(stale) > 0 {
		var warning string
		if msg.staleRemoved, warning, err = approval.Revoke(context.Background(), v, stale); err != nil {
			return approvalActionMsg{err: err}
		}
		if msg.warning == "" {
			msg.warning = warning
		}
	}
	return msg
}
