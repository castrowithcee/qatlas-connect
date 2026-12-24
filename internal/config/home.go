package config

import "path/filepath"

const (
	// ecosystemDirName is the directory below the home directory every Qatlas tool keeps its own folder in.
	ecosystemDirName = ".qatlas"
	// homeDirName is this program's folder inside ecosystemDirName.
	homeDirName = "connect"
)

// defaultDir returns the configuration directory below home.
func defaultDir(home string) string { return filepath.Join(home, ecosystemDirName, homeDirName) }
