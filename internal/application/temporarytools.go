package application

import (
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// TemporaryToolRef is the discovery view of one temporary tool of a connection.
type TemporaryToolRef struct {
	// Tool is a tool ID or a prefix, as in a tools list.
	Tool string `json:"tool"`
	// Until is the instant the tool is refused from, as RFC 3339 in UTC.
	Until string `json:"until"`
}

// temporaryRefs returns the temporary tools of the connection that run at now, nil for none.
func temporaryRefs(connection config.Connection, now time.Time) []TemporaryToolRef {
	var out []TemporaryToolRef
	for _, entry := range connection.WithoutExpiredTools(now).TemporaryTools {
		out = append(out, TemporaryToolRef{Tool: entry.Tool, Until: entry.UntilCanonical()})
	}
	return out
}

// toolsShape says how the connection's tools list shapes what it offers while the temporary tools run.
func toolsShape(connection config.Connection, temporary []TemporaryToolRef) string {
	switch {
	case connection.Tools == nil:
		return ToolsAllPermitted
	case len(connection.Tools) == 0 && len(temporary) == 0:
		return ToolsNone
	}
	return ToolsListed
}
