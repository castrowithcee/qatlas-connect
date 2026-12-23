package provider

import "encoding/hex"

// ShownCommit prepares a commit or blob ID a server reported for one of Qatlas' own messages: anything but a
// complete ID reads "unknown", so a server cannot place text there.
func ShownCommit(id string) string {
	if len(id) != 40 && len(id) != 64 {
		return "unknown"
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "unknown"
	}
	return id
}
