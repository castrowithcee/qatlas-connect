package invokelog

import "strings"

// UnresolvedOperation is what an invoke entry says of an operation no tool was found for: name and version
// as asked for, or neither where name cannot be the ID of a tool. A caller can write anything there, so free
// text and the names of entries that are no invoke stay out of the log.
func UnresolvedOperation(name string, version int) (string, int) {
	if !validToolRef(name) || strings.HasSuffix(name, "*") || managementOperations[name] || IsTargetOperation(name) {
		return "", 0
	}
	if version < 0 || version > maxVersion {
		version = 0
	}
	return name, version
}
