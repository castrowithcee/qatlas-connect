package tui

import "github.com/castrowithcee/qatlas-connect/internal/config"

// connectionLists are the paths, files and forwarded secrets a connection form holds.
func (m *Model) connectionLists() (paths []string, files config.Files, forward []string) {
	// No paths are written as none at all: an empty list would be refused.
	if entries := pathEntries(m.fields); len(entries) > 0 {
		paths = append(paths, entries...)
	}
	// Like paths, a direction without entries is written as none at all.
	if entries := filesEntries(m.fields, filesReadLabel); len(entries) > 0 {
		files.Read = append(files.Read, entries...)
	}
	if entries := filesEntries(m.fields, filesWriteLabel); len(entries) > 0 {
		files.Write = append(files.Write, entries...)
	}
	// A connection form without the forward row has none to keep: the row is there whenever a payload
	// secret exists or the connection lists one.
	if row := m.field(forwardLabel); row != nil {
		forward = append(forward, row.marked()...)
	}
	return paths, files, forward
}
