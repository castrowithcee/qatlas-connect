package tui

import (
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
)

// Texts of faulty entries, kept apart from the large catalogs.
const (
	tImLineFault  textID = "ImLineFault"
	tImLineFaulty textID = "ImLineFaulty"
	tFaultOpened  textID = "FaultOpened"
)

// faultyText is the state of a connection that a fault locks.
const faultyText = "faulty"

func init() {
	for id, texts := range map[textID][2]string{
		tImLineFault:  {"warning   faulty, locked until corrected: %s", "Warnung       fehlerhaft, gesperrt bis zur Korrektur: %s"},
		tImLineFaulty: {"warning   faulty, locked until corrected: %s", "Warnung       fehlerhaft, gesperrt bis zur Korrektur: %s"},
		tFaultOpened: {"this entry is faulty; the connections that use it stay locked until it is corrected and saved",
			"dieser Eintrag ist fehlerhaft; die Connections, die ihn nutzen, bleiben gesperrt, bis er korrigiert und gespeichert ist"},
		valueID(stateLabel, faultyText): {faultyText, "fehlerhaft"},
	} {
		textEN[id], textDE[id] = texts[0], texts[1]
	}
}

// entryFaults are the faults the list and the form of section show for the entry name. A connection also
// shows those of the entries it uses, which lock it as well. Outdated targets have words of their own there.
func (m *Model) entryFaults(name string) []config.Problem {
	switch m.section {
	case sectionConnections:
		return m.cfg.ConnectionFaults(name)
	case sectionServices, sectionCredentials:
		return m.cfg.EntryFaults(problemSections[m.section], name)
	}
	return nil
}

// faultNotes are the lines under a list that say what is wrong with its faulty entries.
func (m *Model) faultNotes() string {
	var b strings.Builder
	for _, name := range m.names {
		for _, p := range m.entryFaults(name) {
			line := m.problemOtherLine(p)
			if p.Name != name || p.Section != problemSections[m.section] {
				line = name + ": " + line
			}
			b.WriteString("\n" + m.wrapped(styles.warning, warningLine(line)))
		}
	}
	return b.String()
}

// idleNotes name the connections that offer no tool. Such a connection is valid, so it is named rather than
// refused, with the same words 'qconnect config validate' uses.
func (m *Model) idleNotes() string {
	var b strings.Builder
	for _, name := range m.names {
		if warning := m.cfg.IdleWarning(name, m.timeNow()); warning != "" {
			b.WriteString("\n" + m.wrapped(styles.warning, warningLine(warning)))
		}
	}
	return b.String()
}

// showFaults places the faults of the entry whose form just opened under its rows.
func (m *Model) showFaults(name string) {
	faults := m.entryFaults(name)
	if name == "" || len(faults) == 0 {
		return
	}
	m.placeProblems(faults, name, true)
	m.say(tr(tFaultOpened))
}

// connectionStateOf is the state the list shows for a saved connection.
func (m *Model) connectionStateOf(name string) string {
	if m.cfg.Faulty(name) {
		return faultyText
	}
	return m.connectionStateText(m.cfg.Connections[name])
}

// importEntryNotes are what a person should know about one entry of an import, below its line.
func (m *Model) importEntryNotes(e manage.ImportEntry) []string {
	names := func(list []string) string { return m.redactor.Apply(strings.Join(list, ", ")) }
	var lines []string
	if len(e.UsesTarget) > 0 {
		lines = append(lines, tr(tImLineUses, names(e.UsesTarget)))
	}
	if len(e.UsedBy) > 0 {
		lines = append(lines, tr(tImLineUsedBy, names(e.UsedBy)))
	}
	if len(e.Access) > 0 {
		lines = append(lines, tr(tImLineAccess, strings.Join(e.Access, ", ")))
	}
	for _, p := range e.Faults {
		lines = append(lines, tr(tImLineFault, m.problemOtherLine(p)))
	}
	return lines
}
