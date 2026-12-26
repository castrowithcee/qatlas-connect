package approval

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// TemporaryItems are the temporary tools of a scope, one item each: the entry, the effects of the tools it covers
// and its end in local time.
func TemporaryItems(entries []vault.TemporaryTool) []string {
	var out []string
	for _, entry := range entries {
		text := entry.Tool
		if len(entry.Effects) > 0 {
			text += " (" + strings.Join(entry.Effects, ", ") + ")"
		}
		if _, err := time.Parse(time.RFC3339, entry.Until); err != nil {
			text += fmt.Sprintf(" until %q, which is no time, so it offers nothing", entry.Until)
		} else {
			text += " until " + ActiveUntilText(entry.Until)
		}
		out = append(out, text)
	}
	return out
}

// TemporaryText is how a person reads the temporary tools of a scope.
func TemporaryText(entries []vault.TemporaryTool) string {
	if len(entries) == 0 {
		return "(none)"
	}
	return strings.Join(TemporaryItems(entries), "; ")
}
