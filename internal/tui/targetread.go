package tui

import (
	"context"
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// pickRead starts the read of a level, or of the URL of the picker, under proof.
func (m *Model) pickRead(lv *pickLevel, cursor string, proof manage.AdminProof, retried bool) tea.Cmd {
	if lv.cancel != nil {
		lv.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	lv.cancel = cancel
	m.pickSeq++
	lv.req, lv.loading, lv.err = m.pickSeq, true, ""
	p := m.targetPick
	req := config.TargetListRequest{Kind: lv.kind(), Parent: lv.parent, Cursor: cursor}
	if lv.server {
		req.Query = lv.query()
	}
	if cursor == "" && p.url == "" {
		lv.sent = req.Query
	}
	svc, connection, draft, rawURL := m.svc, p.connection, p.draft, p.url
	msg := pickLoadedMsg{req: lv.req, replace: cursor == "" || rawURL != "", cursor: cursor, retried: retried}
	return func() tea.Msg {
		switch {
		case rawURL != "" && draft != nil:
			msg.page.Entries, _, msg.err = svc.ResolveDraftTargetURL(ctx, proof, *draft, rawURL)
		case rawURL != "":
			msg.page.Entries, _, msg.err = svc.ResolveTargetURL(ctx, proof, connection, rawURL)
		case draft != nil:
			msg.page, _, msg.err = svc.ListDraftTargets(ctx, proof, *draft, req)
		default:
			msg.page, _, msg.err = svc.ListTargets(ctx, proof, connection, req)
		}
		if targetErrorCode(msg.err) == string(provider.ClassTLS) {
			check := svc.CheckServer(ctx, connection, draft)
			msg.server = &check
		}
		return msg
	}
}

// targetErrorCode is the code of a failed target choice, "" for any other error and for none.
func targetErrorCode(err error) string {
	var choice *manage.TargetChoiceError
	if errors.As(err, &choice) {
		return choice.Code
	}
	return ""
}

// pickFailed shows why the read of msg failed, after the question or the login that may solve it.
func (m *Model) pickFailed(lv *pickLevel, msg pickLoadedMsg) tea.Cmd {
	p := m.targetPick
	lv.err = m.pickError(msg.err)
	if msg.server != nil {
		if note := m.serverNote(*msg.server); note != "" {
			lv.err = note
		}
	}
	again := func() tea.Cmd {
		if m.targetPick != p || !slices.Contains(p.levels, lv) {
			return nil
		}
		if p.draft != nil && m.wizard != nil {
			p.draft.Consent = m.wizard.agreed
		}
		return m.pickRead(lv, msg.cursor, freshProof(), true)
	}
	failed := func() {
		if p.url != "" {
			// The input stays typed in the add menu with the reason.
			m.closePick()
			m.fail = lv.err
		}
	}
	if msg.server != nil && m.screen == screenTargets && m.askDevice(*msg.server, again, failed) {
		return nil
	}
	if targetErrorCode(msg.err) == "admin-required" {
		if msg.retried || m.screen != screenTargets {
			return nil
		}
		// Like every managing action, the read asks for the admin passphrase and repeats itself once.
		return m.requireAdmin(again)
	}
	failed()
	return nil
}
