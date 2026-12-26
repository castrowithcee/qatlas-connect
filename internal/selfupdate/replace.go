package selfupdate

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	kitselfupdate "github.com/castrowithcee/qatlas-kit/selfupdate"
)

// CleanupLeftovers removes the qconnect.exe.old that a Windows update left beside the running program. It
// does nothing elsewhere, is silent, and a failure is no error: the file is retried at the next start.
func CleanupLeftovers() {
	if runtime.GOOS != "windows" {
		return
	}
	executable, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(executable), currentName+".exe") {
		return
	}
	_ = kitselfupdate.CleanupLeftovers(executable)
}
