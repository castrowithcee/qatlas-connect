package tui

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// The values of an approval. A person releases what these rows show, so no value is ever cut and every entry
// of a list stands on a line of its own.

const tApprovalEntries textID = "ApprovalEntries"

func init() {
	textEN[tApprovalEntries], textDE[tApprovalEntries] = "%d entries", "%d Einträge"
}

// approvalHang indents the continuation of a wrapped value beyond the text of the entries, so that it never
// reads as an entry of its own.
const approvalHang = 4

// safeText makes a text that is not trusted safe to print as one line: a registered secret is redacted, and
// invalid UTF-8, control characters and invisible formatting characters are replaced.
func (m *Model) safeText(s string) string {
	s = strings.ToValidUTF8(m.redactor.Apply(s), "�")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '�'
		}
		return r
	}, s)
}

// fieldEntries are the entries of a list field of s, or nil for any other field and without a scope.
func fieldEntries(field string, s *vault.Scope, tools func(string) string) []string {
	if s == nil {
		return nil
	}
	switch field {
	case approval.FieldEffects:
		return s.Effects
	case approval.FieldTargets:
		return s.Targets
	case approval.FieldExclude:
		return s.Exclude
	case approval.FieldTools:
		out := make([]string, len(s.Tools))
		for i, entry := range s.Tools {
			out[i] = tools(entry)
		}
		return out
	case approval.FieldPaths:
		return s.Paths
	case approval.FieldFiles:
		return approval.FileItems(s.FilesRead, s.FilesWrite)
	case approval.FieldForward:
		return approval.ForwardItems(s.Forward)
	}
	return nil
}

// currentRows are the rows of a field as it is configured: text where it has at most one entry, otherwise
// the number of entries and each of them.
func currentRows(field, text string, entries []string) []approvalRow {
	if len(entries) < 2 {
		return []approvalRow{fieldRow(field, text)}
	}
	rows := []approvalRow{fieldRow(field, tr(tApprovalEntries, len(entries)))}
	for _, entry := range entries {
		rows = append(rows, itemRow("  "+entry, 0))
	}
	return rows
}

// changeRows are the rows of a change told by before and after. A side with several entries is counted on the
// field's row and listed below it.
func changeRows(c approval.Change, f approval.FieldChange, tools func(string) string) []approvalRow {
	var items []approvalRow
	side := func(text string, scope *vault.Scope, sign byte) string {
		entries := fieldEntries(f.Field, scope, tools)
		if len(entries) < 2 {
			if f.Field == approval.FieldTools {
				return labelEntries(text, tools)
			}
			return text
		}
		for _, entry := range entries {
			items = append(items, itemRow(string(sign)+" "+entry, sign))
		}
		return tr(tApprovalEntries, len(entries))
	}
	before := side(f.Before, c.Before, '-')
	after := side(f.After, &c.After, '+')
	return append([]approvalRow{fieldRow(f.Field, before+" -> "+after)}, items...)
}

// approvalLines is factLinesIn for the facts of an approval, with the continuation of a value indented.
func approvalLines(facts []styledFact, width, column int) []string {
	var lines []string
	for _, f := range facts {
		if f.drawn != "" || f.value == "" {
			lines = append(lines, factLinesIn([]styledFact{f}, width, column, nil)...)
			continue
		}
		prefix := padLine("", column)
		if f.label != "" {
			prefix = padLine(wordText(f.label)+":", column)
		}
		room := max(width-lipgloss.Width(prefix), 1)
		first := clipCells(f.value, room)
		lines = append(lines, styles.hint.Render(prefix)+f.style.Render(first))
		hang := approvalHang
		if room < 2*approvalHang {
			hang = 0
		}
		indent := strings.Repeat(" ", lipgloss.Width(prefix)+hang)
		for _, part := range wrapCellsLines(f.value[len(first):], room-hang) {
			lines = append(lines, indent+f.style.Render(part))
		}
	}
	return lines
}
