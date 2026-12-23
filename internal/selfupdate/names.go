package selfupdate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

const (
	// currentName is the program's name.
	currentName = "qconnect"
	// formerName is the program's name before the rename. An installation keeps it beside the program as an
	// alias: a link on Linux and macOS, a copy on Windows. Transition until the next major release.
	formerName = "qatlas"
)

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

// followAlias returns the program a former-name alias at path stands for: qconnect beside it, where path is
// a link to exactly that. Any other path comes back as it is.
func followAlias(path, goos string) string {
	if goos == "windows" || filepath.Base(path) != formerName {
		return path
	}
	if target, err := os.Readlink(path); err == nil && target == currentName {
		return filepath.Join(filepath.Dir(path), currentName)
	}
	return path
}

// aliasFormerName makes path, the former name beside the program, a link to the program, in one rename,
// where it is a file or another link. A missing path stays missing, and anything else at it stays as it is.
func aliasFormerName(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(path); err == nil && target == currentName {
			return nil
		}
	} else if !info.Mode().IsRegular() {
		return nil
	}
	return linkOver(path, currentName)
}

// linkOver replaces path by a link to target in one rename.
func linkOver(path, target string) error {
	link := filepath.Join(filepath.Dir(path), ".qconnect-alias-"+strconv.Itoa(os.Getpid())+"-"+
		strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.Symlink(target, link); err != nil {
		return fmt.Errorf("make %s an alias of %s: %w", filepath.Base(path), target, err)
	}
	if err := os.Rename(link, path); err != nil {
		_ = os.Remove(link)
		return fmt.Errorf("make %s an alias of %s: %w", filepath.Base(path), target, err)
	}
	return nil
}

// dropCurrentName removes the program's current name and its manual pages once a release before the rename is
// installed under the former name: that program does not call itself qconnect, so no qconnect may start it.
// It is best effort; what may stay is the newer program, which still is what its name says.
func dropCurrentName(goos, path, manDir string) {
	if info, err := os.Lstat(path); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		if goos == "windows" {
			retire(osFileOps, path)
		} else {
			_ = os.Remove(path)
		}
	}
	// Only regular files: the former name's own page, which may be a link to qconnect.1, is replaced by the
	// install itself.
	removeRegular(manDir, currentName+".1", nil)
	removeRegular(manDir, currentName+"-*.1", nil)
}
