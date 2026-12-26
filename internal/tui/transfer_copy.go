package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// An export can go to the clipboard instead of a file, and the file question of the import takes it as a paste.
// The terminal neither confirms a copy nor says that it cut one off, so the result names the file as the other
// way and the core refuses a text without its end.

const (
	tExportModeCopyNone      textID = "ExportModeCopyNone"
	tExportModeCopyEncrypted textID = "ExportModeCopyEncrypted"
	tExportCopiedTitle       textID = "ExportCopiedTitle"
	tExLineClipboard         textID = "ExLineClipboard"
	tExLineCopied            textID = "ExLineCopied"
	tExLineCopyFallback      textID = "ExLineCopyFallback"
	tImLinePasted            textID = "ImLinePasted"
)

func init() {
	for id, texts := range map[textID][2]string{
		tExportModeCopyNone: {"copy to the clipboard, without secrets",
			"in die Zwischenablage kopieren, ohne Secrets"},
		tExportModeCopyEncrypted: {"copy to the clipboard, with secrets, encrypted with an export passphrase",
			"in die Zwischenablage kopieren, mit Secrets, verschlüsselt mit einer Export-Passphrase"},
		tExportCopiedTitle: {"Export copied", "Export kopiert"},
		tExLineClipboard:   {"copies    to the clipboard, no file is written", "Kopie         in die Zwischenablage, ohne Datei"},
		tExLineCopied: {"copied    %d characters handed to the terminal; on the other computer, paste them at the file question of import",
			"kopiert       %d Zeichen an das Terminal übergeben; auf dem anderen Rechner in die Dateifrage des Imports einfügen"},
		tExLineCopyFallback: {"hint      if the import finds the text incomplete, the terminal cut it off: export to a file instead",
			"Hinweis       ist der Text für den Import unvollständig, hat das Terminal ihn gekürzt: dann in eine Datei exportieren"},
		tImLinePasted: {"source    pasted text", "Quelle        eingefügter Text"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

// askExportDestination goes on to the file question, or to the preview of an export that is copied.
func (m *Model) askExportDestination() tea.Cmd {
	if m.export.copy {
		m.dropQuestion()
		return m.previewExport()
	}
	m.askExportTarget()
	return nil
}

// previewExport shows what the export takes. Nothing is read or written yet: the preview never holds a secret
// value.
func (m *Model) previewExport() tea.Cmd {
	e := m.export
	res, err := m.svc.PreviewExport(e.selection())
	if err != nil {
		m.fail = m.redactor.Apply(err.Error())
		return nil
	}
	e.view.reset()
	e.lines = m.exportLines(res, true)
	e.step = exportPreview
	return nil
}

// copiedExport makes the text of an export to copy; opts is nil for one without secrets.
func copiedExport(svc *manage.Service, proof manage.AdminProof, sel manage.ExportSelection, opts *manage.SecretExport) exportDoneMsg {
	text, res, err := svc.ExportConfigText(proof, sel, opts)
	return exportDoneMsg{res: res, err: err, text: text}
}

// handOverExport hands the text of a copied export to the terminal as it is: copyText would clean it, and the
// core lets secrets into it only encrypted.
func (m *Model) handOverExport(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	// First, so a long list of entries never scrolls them away.
	m.export.lines = append([]string{tr(tExLineCopied, len(text)), tr(tExLineCopyFallback)}, m.export.lines...)
	return tea.SetClipboard(text)
}

// exportDestinationLines say where the export goes.
func (m *Model) exportDestinationLines(preview bool) []string {
	switch {
	case !m.export.copy:
		return []string{tr(tExLineFile, m.redactor.Apply(m.export.target))}
	case preview:
		return []string{tr(tExLineClipboard)}
	}
	return nil
}

func (e *exportState) doneTitle() textID {
	if e.copy {
		return tExportCopiedTitle
	}
	return tExportWrittenTitle
}

// pasteImport takes a paste of several lines at the file question as the export itself, which a path never is,
// and reports whether it did.
func (m *Model) pasteImport(content string) (tea.Cmd, bool) {
	e := m.imp
	if e == nil || e.step != importFile || e.working != "" || m.question == nil || m.modal != m.question ||
		!strings.ContainsAny(strings.TrimSpace(content), "\r\n") {
		return nil, false
	}
	m.clearMessages()
	e.text = content
	return m.planImport(manage.ImportModeCreate, planProbe), true
}

// importSourceLine says what the import reads.
func (m *Model) importSourceLine(plan *manage.ImportPlan) string {
	if m.imp.text != "" {
		return tr(tImLinePasted)
	}
	return tr(tExLineFile, m.redactor.Apply(plan.Source))
}
