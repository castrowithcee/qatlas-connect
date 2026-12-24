package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// No row of the form shows the temporary tools: an edited connection keeps them, and a copy, whose approval would
// release them unseen, starts without any.
func TestTheFormKeepsTemporaryToolsAndACopyHasNone(t *testing.T) {
	entries := []config.TemporaryTool{{Tool: "bookstack.pages.get", Until: "2130-01-02T10:00:00Z"}}
	m, path := timedModel(t, config.Connection{TemporaryTools: entries})
	openEntryForm(t, m, sectionConnections, "wiki")
	focusField(t, m, "description")
	pump(t, m, "x")
	if got := saveForm(t, m, path); got.Description != "x" || !slices.Equal(got.TemporaryTools, entries) {
		t.Errorf("saved = %+v, want the entries kept", got)
	}

	m.screen = screenList
	selectRow(m, "wiki")
	pump(t, m, "C", "f2")
	if copied, ok := savedConfig(t, path).Connections["wiki-copy"]; m.fail != "" || !ok || copied.TemporaryTools != nil {
		t.Errorf("copy = %+v, %v, %s, want one without temporary tools", copied, ok, m.fail)
	}
}

// The approval of a new connection names every temporary tool it releases, with its end.
func TestApprovalDetailShowsTemporaryTools(t *testing.T) {
	change := approval.Change{Connection: "wiki", New: true, After: vault.Scope{Provider: "bookstack",
		TemporaryTools: []vault.TemporaryTool{{Tool: "bookstack.pages.delete", Until: "2030-01-02T10:00:00Z", Effects: []string{"delete"}}}}}
	got := strings.Join(approvalDetailRows(change), "\n")
	if !strings.Contains(got, approval.FieldTemporaryTools) || !strings.Contains(got, "bookstack.pages.delete (delete) until 2030-01-02") {
		t.Errorf("detail:\n%s", got)
	}
	change.After.TemporaryTools = nil
	if got := strings.Join(approvalDetailRows(change), "\n"); strings.Contains(got, approval.FieldTemporaryTools) {
		t.Errorf("a connection without temporary tools shows them:\n%s", got)
	}
}
