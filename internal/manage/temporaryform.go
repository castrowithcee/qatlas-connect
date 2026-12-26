package manage

import (
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// TemporaryView is what a surface shows beside the tools of a connection it lists, by tool ID.
type TemporaryView struct {
	// Entries are the running temporary entries that offer the tool, as TemporaryEntriesOf returns them. An entry
	// that covers no registered tool stands under its own Tool.
	Entries map[string][]config.TemporaryTool
	// Lasting holds the tools the connection's selection offers without an end.
	Lasting map[string]bool
}

// TemporaryViewOf returns the view of the connection name of cfg at now.
func TemporaryViewOf(cfg *config.Config, name string, now time.Time) TemporaryView {
	conn, metadata := cfg.Connections[name], providerOf(cfg, name)
	view := TemporaryView{Entries: map[string][]config.TemporaryTool{}, Lasting: map[string]bool{}}
	covered := map[string]bool{}
	for _, tool := range metadata.Tools {
		view.Lasting[tool.ID] = config.SelectionOffers(metadata, conn.Tools, conn.Effects, tool)
		for _, entry := range runningEntriesOf(metadata, conn, tool.ID, now) {
			view.Entries[tool.ID] = append(view.Entries[tool.ID], entry)
			covered[entry.Tool] = true
		}
	}
	for _, entry := range conn.WithoutExpiredTools(now).TemporaryTools {
		if !covered[entry.Tool] {
			view.Entries[entry.Tool] = append(view.Entries[entry.Tool], entry)
		}
	}
	return view
}

// SettleTemporaryEdits returns the edits to apply to the connection name of cfg when the same save also sets its
// selection. Beside a selection that offers its tools without an end a temporary entry has no meaning, which
// EditTemporaryTools refuses: a running one ends here, and an edit that would offer one falls away. An edit that
// ends an entry no longer there falls away too.
func SettleTemporaryEdits(cfg *config.Config, name string, now time.Time, edits []TemporaryEdit) []TemporaryEdit {
	conn, metadata := cfg.Connections[name], providerOf(cfg, name)
	has := func(tool string) bool {
		return slices.ContainsFunc(conn.TemporaryTools, func(entry config.TemporaryTool) bool { return entry.Tool == tool })
	}
	var out []TemporaryEdit
	for _, edit := range edits {
		if edit.Span <= 0 && has(edit.Tool) || edit.Span > 0 && !lastingEntry(metadata, conn, edit.Tool) {
			out = append(out, edit)
		}
	}
	for _, tool := range conn.RunningTools(now) {
		if !lastingEntry(metadata, conn, tool) {
			continue
		}
		out = slices.DeleteFunc(out, func(edit TemporaryEdit) bool { return edit.Tool == tool })
		out = append(out, TemporaryEdit{Tool: tool})
	}
	return out
}

// lastingEntry reports whether the selection of conn offers every tool that entry names, at least one, without
// an end.
func lastingEntry(metadata config.ProviderMetadata, conn config.Connection, entry string) bool {
	named := false
	for _, tool := range metadata.Tools {
		if !config.ToolListCovers(metadata.ID, []string{entry}, tool) {
			continue
		}
		if !config.SelectionOffers(metadata, conn.Tools, conn.Effects, tool) {
			return false
		}
		named = true
	}
	return named
}
