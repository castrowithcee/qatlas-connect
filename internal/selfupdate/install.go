package selfupdate

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	maxManpageSize  = 2 << 20
	maxSubpages     = 200
	maxSubpagesSize = 16 << 20
)

// installation is where a release goes: the running program, <prefix>/bin/qconnect, and its manual pages in
// <prefix>/share/man/man1.
type installation struct {
	program         string
	manDir, manpage string
}

// installationOf checks that the running program is <prefix>/bin/qconnect, a regular file. Under any other
// name, the former one included, nothing is replaced.
func (c *Client) installationOf() (installation, error) {
	executable := c.Executable
	if executable == "" {
		var err error
		if executable, err = os.Executable(); err != nil {
			return installation{}, fmt.Errorf("locate running executable: %w", err)
		}
	}
	absolute, err := filepath.Abs(executable)
	if err != nil {
		return installation{}, fmt.Errorf("resolve executable path: %w", err)
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return installation{}, fmt.Errorf("inspect installed executable: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return installation{}, &UnsupportedInstallationError{Reason: "the running executable must be a regular file, not a symlink; start " + currentName + " itself instead of a link to it"}
	}
	name := currentName
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binDir := filepath.Dir(absolute)
	if filepath.Base(absolute) != name || filepath.Base(binDir) != "bin" {
		return installation{}, &UnsupportedInstallationError{Reason: "the running program is " + absolute +
			"; install the release as <prefix>/bin/" + name + " and run it under that name"}
	}
	manDir := filepath.Join(filepath.Dir(binDir), "share", "man", "man1")
	return installation{program: absolute, manDir: manDir, manpage: filepath.Join(manDir, currentName+".1")}, nil
}

// installSubpages puts the manual pages qconnect-<name>.1 of the verified archive beside qconnect.1 and,
// when it installed all of the archive's, removes the qconnect-*.1 files that the archive no longer has. An
// archive without any such page removes none. The pages are secondary: whatever does not fit the name,
// count, or size limits, or cannot be installed, is left out and never fails the update.
func installSubpages(manDir, archive string) {
	pages, complete := subpages(archive)
	staged := map[string]string{}
	for name, body := range pages {
		path, err := stageFile(manDir, ".qconnect-man-*", body, 0o644)
		if err != nil {
			complete = false
			continue
		}
		defer os.Remove(path)
		staged[name] = path
	}
	for name, path := range staged {
		if err := os.Rename(path, filepath.Join(manDir, name)); err != nil {
			complete = false
		}
	}
	if complete && len(staged) > 0 {
		removeRegular(manDir, currentName+"-*.1", staged)
	}
}

// subpages reads the manual pages qconnect-<name>.1 directly under share/man/man1/ of the .tar.gz archive,
// by file name. complete says that no entry that looked like one was left out.
func subpages(archive string) (pages map[string][]byte, complete bool) {
	file, err := os.Open(archive)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, false
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	pages, complete = map[string][]byte{}, true
	var total int64
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return pages, complete
		}
		if err != nil {
			return pages, false
		}
		dir, base := path.Split(strings.TrimPrefix(header.Name, "./"))
		if header.Typeflag != tar.TypeReg || dir != "share/man/man1/" || !strings.HasPrefix(base, currentName+"-") ||
			!strings.HasSuffix(base, ".1") {
			continue
		}
		if _, replaces := pages[base]; !subpageName.MatchString(base) || (!replaces && len(pages) >= maxSubpages) {
			complete = false
			continue
		}
		body, err := io.ReadAll(io.LimitReader(reader, maxManpageSize+1))
		if err != nil || len(body) > maxManpageSize || total+int64(len(body))-int64(len(pages[base])) > maxSubpagesSize {
			complete = false
			continue
		}
		total += int64(len(body)) - int64(len(pages[base]))
		pages[base] = body
	}
}

func stageFile(dir, pattern string, body []byte, mode os.FileMode) (path string, err error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	path = file.Name()
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(path)
		}
	}()
	if err = file.Chmod(mode); err != nil {
		return "", err
	}
	if _, err = file.Write(body); err != nil {
		return "", err
	}
	return path, file.Sync()
}
