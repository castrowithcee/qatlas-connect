package tui

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// localAccessRows are the rows of the summary for what conn reaches on this machine: the directories it is
// bound to and those it may read files from and write files to. No step asks for them, they come from the
// connection the setup started from, and saving approves them. There are none without such a list.
func (m *Model) localAccessRows(conn config.Connection) []summaryPair {
	var rows []summaryPair
	for _, list := range []struct {
		label   string
		entries []string
	}{{pathsLabel, conn.Paths}, {filesReadLabel, conn.Files.Read}, {filesWriteLabel, conn.Files.Write}} {
		label := labelText(list.label)
		for _, entry := range list.entries {
			rows = append(rows, summaryPair{label, m.safeText(entry)})
			label = ""
		}
	}
	return rows
}

// plainSummary draws the pairs without a frame.
func (m *Model) plainSummary(pairs []summaryPair) string {
	var b strings.Builder
	for _, pair := range pairs {
		b.WriteString(m.row(false, padLine(pair.label, summaryLabelWidth)+" "+pair.value) + "\n")
	}
	return b.String()
}

// scrolledSummary draws the pairs from the scroll position on, with foot under them, for a
// summary that does not fit the screen. around counts the line breaks of everything else on it.
func (m *Model) scrolledSummary(pairs []summaryPair, foot string, around int) string {
	w := m.wizard
	lines := strings.Split(strings.TrimSuffix(m.plainSummary(pairs), "\n"), "\n")
	// The line of the position takes one of the rows.
	w.page = max(m.height-around-strings.Count(foot, "\n")-2, 1)
	shown := w.scroll.window(lines, w.page, false)
	position := m.wrapped(styles.hint, w.scroll.position(len(lines), len(shown)))
	return strings.Join(shown, "\n") + "\n" + position + "\n" + foot
}

// serviceSummary names a service in the summary; one without a base URL has its addresses in rows of their own.
func serviceSummary(name, state, baseURL string) string {
	if baseURL == "" {
		return name + " " + state
	}
	return name + " " + state + " · " + config.MaskURL(baseURL)
}

// withAddressRows inserts the addresses of the service behind the row of the service.
func (m *Model) withAddressRows(rows []summaryPair, cfg *config.Config, service string) []summaryPair {
	label, at := labelText("server"), 2
	for _, a := range m.serviceAddressTexts(cfg, cfg.Services[service]) {
		rows = slices.Insert(rows, at, summaryPair{label, tr(tAddressSummaryOfName, a.name, a.text)})
		label, at = "", at+1
	}
	return rows
}
