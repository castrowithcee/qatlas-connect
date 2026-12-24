package vault

import (
	"slices"
	"time"
)

// GapTemporaryTools marks a change that adds, lengthens or widens a temporary tool, or that lets one still running
// reach further, which no token covers, whatever its model holds. Dropping or shortening one is left to the model.
const GapTemporaryTools = "temporary tools"

// temporaryCovered reports whether the temporary tools of c leave the change to the models: each stays within one
// the connection's own approval old holds, and while one runs at now, nothing that bounds it, such as the targets,
// goes beyond that approval. A model is never asked, since a person released the entries for this connection alone.
func temporaryCovered(old Approval, approved bool, c openChange, now time.Time) bool {
	entries := c.scope.TemporaryTools
	if len(entries) == 0 || c.change.Kind == ChangeDelete {
		return true
	}
	if !approved {
		return false
	}
	running := false
	for _, entry := range entries {
		if !slices.ContainsFunc(old.Scope.TemporaryTools, entry.within) {
			return false
		}
		running = running || entry.runs(now)
	}
	if !running {
		return true
	}
	// Effects and the tools list release other tools and do not bound a temporary one.
	bound := old
	bound.Scope.Effects, bound.Scope.Tools = c.scope.Effects, c.scope.Tools
	return len(coverGaps(bound, c.scope, c.id, nil)) == 0
}

// within reports whether t releases no more than base: the same entry, no later end and no further effect.
func (t TemporaryTool) within(base TemporaryTool) bool {
	return t.Tool == base.Tool && subset(t.Effects, base.Effects) &&
		(t.Until == base.Until || shorterLimit(base.Until, t.Until))
}

// runs reports whether the end of t lies after now. An end that does not read counts as past.
func (t TemporaryTool) runs(now time.Time) bool {
	at, err := time.Parse(time.RFC3339, t.Until)
	return err == nil && now.Before(at)
}
