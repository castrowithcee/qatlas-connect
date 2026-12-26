package selfupdate

import (
	"os"
	"path/filepath"
	"regexp"
)

// currentName is the program's name.
const currentName = "qconnect"

// subpageName is the only form of a manual page besides qconnect.1 that an archive may install.
var subpageName = regexp.MustCompile(`^qconnect-[a-z0-9-]+\.1$`)

// removeRegular removes the regular files in dir whose name matches pattern, except those in keep.
func removeRegular(dir, pattern string, keep map[string]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if ok, _ := filepath.Match(pattern, entry.Name()); !ok || entry.Type() != 0 {
			continue
		}
		if _, kept := keep[entry.Name()]; !kept {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
