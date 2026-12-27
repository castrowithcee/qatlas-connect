package tui

import (
	"os"
	"strings"
	"testing"
)

// The import shows what is wrong with an entry, writes it, and the list, the form and the correction follow.
func TestAnImportedFaultIsShownAndCorrected(t *testing.T) {
	path := importFixture(t, exportWithout)
	data, err := os.ReadFile(path)
	mustNoError(t, err)
	text := strings.Replace(string(data), "        service: wiki\n",
		"        service: wiki\n        paths:\n            - elsewhere:/work\n", 1)
	mustNoError(t, os.WriteFile(path, []byte(text), 0o600))

	v := plainImportTarget(t)
	m := v.m
	v.startImport("")
	v.importTo(importPreview, path, false, 0)
	v.wantContains("faulty, locked until corrected: connection docs", "3 to create")
	v.pump("ctrl+s")
	v.wantImportStep(importResult)
	v.wantContains("faulty, locked until corrected: docs")
	v.pump("enter")

	m.openSection(sectionConnections)
	screenOf(m)
	if !m.cfg.Faulty("docs") || !strings.Contains(m.faultNotes(), "connection docs") {
		t.Fatalf("the list does not name the fault: %q", m.faultNotes())
	}
	if got := m.cells("docs"); got[1] != faultyText {
		t.Errorf("state = %q, want %q", got[1], faultyText)
	}
	m.openForm("docs")
	if len(m.problems.rows[pathsLabel]) == 0 {
		t.Errorf("the form does not show the fault at its row: %+v", m.problems)
	}
	conn := m.cfg.Connections["docs"]
	conn.Paths = []string{"~/work"}
	mustNoError(t, m.cfg.SetConnection("docs", conn))
	mustNoError(t, m.store.Save(m.cfg))
	if m.cfg.Faulty("docs") || m.faultNotes() != "" {
		t.Error("the correction did not end the lock")
	}
}
