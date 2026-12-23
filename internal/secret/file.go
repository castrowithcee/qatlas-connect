package secret

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	yaml "go.yaml.in/yaml/v3"
)

// FileName is the plaintext credential file of earlier versions, beside config.yaml. No secret is resolved
// from it: it is only read to carry its entries into the vault ('qconnect vault migrate'), and to see what
// still lies on disk.
const FileName = "credentials.yaml"

// fileVersion is the schema version of the fallback file.
const fileVersion = 1

// File modes. The file holds secrets in clear text, so it is readable by its owner only.
const (
	fileMode = 0o600
	dirMode  = 0o700
)

// header explains the file to whoever finds it later. It is a comment, so reading it back is unaffected.
const header = `# Qatlas Connect plaintext credential file of an earlier version.
#
# This file holds secrets in clear text. No secret is read from it any more: run 'qconnect vault migrate'
# to move its entries into the vault and remove this file.
#
# The file must stay readable by its owner alone (mode 0600).
`

// File is the plaintext credential file. A nil-free zero value is not useful; use NewFile.
type File struct{ path string }

// NewFile returns the file at path. The file does not have to exist.
func NewFile(path string) *File { return &File{path: path} }

// Path returns where the file sits.
func (f *File) Path() string { return f.path }

// content is the on-disk shape. allow_plaintext is what earlier versions switched delivery on with; it is
// still decoded and written back, and decides nothing.
type content struct {
	Version        int                          `yaml:"version"`
	AllowPlaintext bool                         `yaml:"allow_plaintext"`
	Credentials    map[string]map[string]string `yaml:"credentials,omitempty"`
}

// All returns every credential and role this file holds; an absent or empty file holds none. It is how
// 'qconnect vault migrate' reads what to carry into the vault.
func (f *File) All() (map[string]map[string]string, error) {
	c, err := f.load()
	if err != nil {
		if errors.Is(err, errNoFile) {
			return nil, nil
		}
		return nil, err
	}
	out := make(map[string]map[string]string, len(c.Credentials))
	for credential, roles := range c.Credentials {
		copied := make(map[string]string, len(roles))
		for role, value := range roles {
			copied[role] = value
		}
		out[credential] = copied
	}
	return out, nil
}

// Pending reports whether entries wait to be carried into the vault. A file that cannot be read counts,
// since it may hold some and 'qconnect vault migrate' names what is wrong with it.
func (f *File) Pending() bool {
	entries, err := f.All()
	if err != nil {
		return true
	}
	for _, roles := range entries {
		if len(roles) > 0 {
			return true
		}
	}
	return false
}

// Delete removes one entry. The file itself stays, even once empty: only 'qconnect vault migrate' removes it.
func (f *File) Delete(credential, role string) error {
	c, err := f.load()
	if err != nil {
		// An absent or empty file simply holds nothing to delete.
		if errors.Is(err, errNoFile) {
			return ErrNoEntry
		}
		return err
	}
	if _, ok := c.Credentials[credential][role]; !ok {
		return ErrNoEntry
	}
	delete(c.Credentials[credential], role)
	if len(c.Credentials[credential]) == 0 {
		delete(c.Credentials, credential)
	}
	return f.write(c)
}

// PermissionError reports a plaintext file that other users can read. It names the file and the way
// to fix it, and like every other message about this file it quotes no line of its content.
type PermissionError struct {
	Path string
	Mode fs.FileMode
}

func (e *PermissionError) Error() string {
	return fmt.Sprintf("%s holds secrets in clear text but its mode is %04o; it is not read until it is "+
		"private again: chmod 600 %s", e.Path, e.Mode.Perm(), e.Path)
}

// checkMode refuses a file that is readable or writable by anyone but its owner. The file is the one
// place in this project where a secret sits in clear text, so a widened mode is a defect to report rather
// than a detail to ignore, the same way ssh refuses a private key that others can read.
//
// Windows is exempt because the check cannot mean anything there. Access is governed by ACLs, and os.Stat
// synthesises a mode from the read-only attribute alone, so every ordinary file reports 0666 and would be
// refused.
func checkMode(path string, info fs.FileInfo) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return &PermissionError{Path: path, Mode: perm}
	}
	return nil
}

// Holds reports whether the file keeps an entry for the pair: a copy of a secret in a file nothing resolves
// from is still a copy of that secret. A file that cannot be read is an error, which the caller has to
// treat as "cannot tell" rather than as "nothing there".
func (f *File) Holds(credential, role string) (bool, error) {
	c, err := f.load()
	switch {
	case errors.Is(err, errNoFile):
		return false, nil
	case err != nil:
		return false, err
	}
	return c.Credentials[credential][role] != "", nil
}

// errNoFile is what load reports for an absent or empty file.
var errNoFile = errors.New("there is no plaintext credential file")

// load returns what is on disk. An absent or empty file reports errNoFile.
func (f *File) load() (content, error) {
	info, err := statFile(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return content{}, errNoFile
		}
		return content{}, fmt.Errorf("cannot read %s: %w", f.path, err)
	}
	if err := checkMode(f.path, info); err != nil {
		return content{}, err
	}

	data, err := readWhole(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return content{}, errNoFile
		}
		return content{}, fmt.Errorf("cannot read %s: %w", f.path, err)
	}

	var c content
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		// An empty file carries no entry, so it is as inert as an absent one.
		if errors.Is(err, io.EOF) {
			return content{}, errNoFile
		}
		// The message names the file, never a line of it: every line may be a secret.
		return content{}, fmt.Errorf("cannot read %s: the file is not a valid credential file", f.path)
	}
	return c, nil
}

// write replaces the file atomically with mode 0600, the same way the configuration store does.
func (f *File) write(c content) error {
	body, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("cannot encode %s", f.path)
	}
	data := append([]byte(header), body...)

	target := f.path
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("cannot create %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".qatlas-credentials-*.tmp")
	if err != nil {
		return fmt.Errorf("cannot write next to %s: %w", target, err)
	}
	name := tmp.Name()
	moved := false
	defer func() {
		if !moved {
			_ = os.Remove(name)
		}
	}()

	// CreateTemp already uses 0600; making it explicit keeps an umask from widening it.
	if err := os.Chmod(name, fileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cannot set the permissions of %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cannot write %s: %w", name, err)
	}
	if err := renameFile(name, target); err != nil {
		return fmt.Errorf("cannot replace %s: %w", target, err)
	}
	moved = true
	return nil
}
