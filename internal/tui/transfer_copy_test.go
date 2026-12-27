package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// copyExport walks an export to its preview over the mode row and returns what ctrl+s hands to the terminal.
func copyExport(t *testing.T, v *exportViews, row int, encrypted bool) string {
	t.Helper()
	m := v.m
	v.pump("up", " ", "enter")
	for range row {
		v.pump("down")
	}
	v.pump("enter")
	if encrypted {
		v.type_(testExportPass)
		v.pump("enter")
		v.type_(testExportPass)
		v.pump("enter")
	}
	if m.export.step != exportPreview {
		t.Fatalf("step %v fail %q, want the preview without a file question:\n%s", m.export.step, m.fail, screenOf(m))
	}
	v.wantContains("no file is written", "ctrl+s copy")
	_, cmd := m.Update(keyMsg("ctrl+s"))
	if cmd == nil {
		t.Fatalf("ctrl+s = fail %q, want the export made", m.fail)
	}
	_, cmd = m.Update(cmd())
	text, ok := clipboardOf(cmd)
	if !ok || m.export.step != exportResult {
		t.Fatalf("ctrl+s = step %v fail %q, want the export handed to the terminal", m.export.step, m.fail)
	}
	v.wantContains("Export copied", "characters handed to the terminal", "export to a file instead")
	return text
}

func TestCopiedExportIsPastedIntoTheImport(t *testing.T) {
	source, _ := vaultExportModel(t)
	source.startExport(testExportVaultPass)
	text := copyExport(t, source, 3, true)
	source.assertHidden(testExportCanary, testExportPass)
	if strings.Contains(text, testExportCanary) || !strings.HasPrefix(text, "-----BEGIN AGE ENCRYPTED FILE-----\n") {
		t.Fatalf("the copy is no encrypted text: %.60q", text)
	}

	v := vaultImportTarget(t)
	v.startImport(testExportVaultPass)
	v.paste(text[:len(text)/2])
	v.wantImportStep(importFile)
	if !strings.Contains(v.m.fail, "incomplete") {
		t.Fatalf("half of the text = fail %q, want it refused as incomplete", v.m.fail)
	}
	v.paste(strings.ReplaceAll(text, "\n", "\r"))
	v.wantImportStep(importPassphrase)
	v.type_(testExportPass)
	v.pump("enter", "enter")
	v.wantImportStep(importPreview)
	v.wantContains("pasted text", "reader")
	v.pump("ctrl+s")
	v.wantImportStep(importResult)
	if !importedConnection(t, v.m, "docs") {
		t.Error("the pasted export was not imported")
	}
	v.assertHidden(testExportCanary, testExportPass)
}

func TestCopiedExportWithoutSecretsAndBack(t *testing.T) {
	source, _ := plainExportModel(t)
	source.startExport("")
	text := copyExport(t, source, 2, false)

	v := plainImportTarget(t)
	v.startImport("")
	v.paste(text)
	v.wantImportStep(importMode)
	v.pump("esc")
	v.wantImportStep(importFile)
	v.typePath("missing.yaml")
	v.pump("enter")
	if v.m.imp.text != "" || !strings.Contains(v.m.fail, "missing.yaml") {
		t.Errorf("a file named after a paste = fail %q, want the file read", v.m.fail)
	}
}

func TestARefusedCreateKeepsThePastedText(t *testing.T) {
	source, _ := plainExportModel(t)
	source.startExport("")
	text := copyExport(t, source, 2, false)

	v := plainImportTarget(t)
	m := v.m
	seedTarget(t, m)
	v.startImport("")
	v.typePath("other.yaml")
	v.pump("enter")
	v.wantImportStep(importFile)
	v.paste(text)
	v.wantImportStep(importMode)
	v.pump("enter")
	v.wantImportStep(importMode)
	if !strings.Contains(m.fail, "already has") {
		t.Fatalf("create = fail %q, want the names the target has", m.fail)
	}
	v.pump("down", "enter")
	v.wantImportStep(importPreview)
	v.wantContains("mode      merge", "pasted text")
	if strings.Contains(screenOf(m), "other.yaml") {
		t.Error("the preview names the file typed before the paste")
	}
	left := m.imp
	v.pump("esc", "esc")
	v.wantImportStep(importFile)
	if left.text != "" {
		t.Error("the pasted text outlived the step back to the file question")
	}
	v.paste(text)
	v.wantImportStep(importMode)
	m.cancelImport()
	if left.text != "" {
		t.Error("the pasted text outlived the import")
	}
}

func TestEscOnTheCopyPreviewGoesBackToTheMode(t *testing.T) {
	v, _ := plainExportModel(t)
	v.startExport("")
	v.pump("up", " ", "enter", "down", "down", "enter", "esc")
	if v.m.export == nil || v.m.export.step != exportMode {
		t.Fatalf("esc = %+v, want the mode question", v.m.export)
	}
}

// paste hands text to the editor the way a terminal does and runs what it starts.
func (v *exportViews) paste(text string) {
	v.t.Helper()
	_, cmd := v.m.Update(tea.PasteMsg{Content: text})
	deliver(v.m, cmd)
	v.views = append(v.views, v.m.render(), screenOf(v.m))
}
