package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
)

// Saving from the leave question does what F2 does: the change is approved, and the editor is not left busy.
func TestSavingFromTheLeaveQuestionApprovesTheConnection(t *testing.T) {
	const passphrase = "correct horse battery staple"
	dir := filepath.Join(t.TempDir(), "qconnect")
	store, cfg, v := newApprovalFixture(t, dir, passphrase)
	if _, _, err := approval.Approve(context.Background(), cfg, v, nil); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
	m := openApprovalModel(t, store, dir)

	openEntryForm(t, m, sectionConnections, "personal")
	focusRole(t, m, "description")
	typeText(t, m, "for the wiki")
	m.field(pathsLabel).entries = []string{t.TempDir()}
	pump(t, m, "esc")
	if m.screen != screenLeave {
		t.Fatalf("screen %v, want the leave question", m.screen)
	}
	pump(t, m, "f2")
	unlockWithAdminPassphrase(t, m, passphrase)

	if m.fail != "" || m.screen != screenList || !strings.Contains(m.said(), "approved") {
		t.Errorf("screen %v, status %q, error %q, want the list and the approval", m.screen, m.said(), m.fail)
	}
	if m.vaultBusy || m.writes != 0 || m.busy != "" {
		t.Errorf("still busy: vault %v, writes %d, %q", m.vaultBusy, m.writes, m.busy)
	}
	if got := m.cfg.Connections["personal"].Description; got != "for the wiki" {
		t.Errorf("description = %q, want it saved", got)
	}
	if !isApproved(t, dir, passphrase, m.cfg, "personal") {
		t.Error("the saved connection was not approved")
	}
}
