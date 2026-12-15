package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The mode step of an export asks whether and how it holds secrets, and whether it goes to a file or to the
// clipboard.

// exportModes are the answers of the mode step. Plain secrets are never copied: a clipboard may be kept,
// listed or synchronised.
var exportModes = []struct {
	kind exportKind
	copy bool
	text textID
}{
	{exportWithout, false, tExportModeNone},
	{exportEncrypted, false, tExportModeEncrypted},
	{exportUnencrypted, false, tExportModePlain},
	{exportWithout, true, tExportModeCopyNone},
	{exportEncrypted, true, tExportModeCopyEncrypted},
}

// enterExportMode shows the secrets question.
func (m *Model) enterExportMode() {
	e := m.export
	e.step = exportMode
	e.secretsReason = m.secretsUnavailable()
	e.mode = m.exportModeList(e.secretsReason != "", e.mode)
}

// exportModeList is the kit list of the mode step on its first row, or on the marked one of before. A row
// with secrets is dimmed and says it is not possible where secretsReason holds; choosing it only says why.
func (m *Model) exportModeList(blocked bool, before *kittui.List) *kittui.List {
	spec := kittui.ListSpec{Columns: []kittui.Column{{Title: columnID("MODE"), Tone: func(cell string) kittui.TextStyle {
		if strings.HasSuffix(cell, tr(tExportNotPossible)) {
			return kittui.StyleHint
		}
		return kittui.StyleText
	}}}, Keys: listKeys(""), Search: kittui.SearchNone, Wrap: true, Empty: tFormNothingConfiguredYet}
	list, err := kittui.NewList(spec, keymap, translator(false))
	var items []kittui.ListItem
	for i, mode := range exportModes {
		row := tr(mode.text)
		if mode.kind != exportWithout && blocked {
			row += tr(tExportNotPossible)
		}
		items = append(items, kittui.ListItem{ID: choiceID(i), Cells: []string{row}})
	}
	if err == nil {
		err = list.SetItems(items)
	}
	if err != nil {
		panic("the list of the export modes is invalid: " + err.Error())
	}
	if before != nil {
		if id, ok := before.Selected(); ok {
			list.Select(id)
		}
	}
	return list
}

func (m *Model) updateExportMode(key tea.KeyPressMsg) tea.Cmd {
	e := m.export
	if !keyIs(key, actEnter) {
		e.mode.Update(key)
		return nil
	}
	m.clearMessages()
	i, ok := chosen(e.mode, len(exportModes))
	if !ok {
		return nil
	}
	e.kind, e.copy = exportModes[i].kind, exportModes[i].copy
	if e.kind == exportWithout {
		return m.askExportDestination()
	}
	if e.secretsReason = m.secretsUnavailable(); e.secretsReason != "" {
		m.fail = e.secretsReason
		return nil
	}
	// The secrets are read under this window's admin session, which the vault passphrase proves.
	return m.requireAdmin(func() tea.Cmd {
		if e.kind == exportUnencrypted {
			e.step = exportPlainConfirm
			return nil
		}
		m.askExportPassphrase()
		return nil
	})
}
