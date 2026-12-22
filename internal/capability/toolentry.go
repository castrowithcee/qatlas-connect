package capability

import (
	"slices"
	"strings"
)

// ValidToolEntry reports whether entry is written like a tool ID, or like a prefix of one ending in ".*",
// whether or not a tool of that name is registered.
func ValidToolEntry(entry string) bool {
	segments := strings.Split(strings.TrimSuffix(entry, ".*"), ".")
	return !slices.ContainsFunc(segments, func(s string) bool { return !validSegment(s) })
}
