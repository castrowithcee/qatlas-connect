package provider

import (
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// The places crypto/x509 reads the system certificates from on Linux when the environment names none.
var (
	osCertFiles = []string{
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/pki/tls/certs/ca-bundle.crt",
		"/etc/ssl/ca-bundle.pem",
		"/etc/pki/tls/cacert.pem",
		"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem",
		"/etc/ssl/cert.pem",
	}
	osCertDirs = []string{"/etc/ssl/certs", "/etc/pki/tls/certs"}
)

// osRoots returns the operating system's certificates. It reads them again once a file or directory they come
// from changed, since a process may live long.
var osRoots = systemRoots.load

var systemRoots rootsCache

type rootsCache struct {
	sync.Mutex
	stamp string
	pool  *x509.CertPool
}

// load fails rather than answer with certificates it read earlier, so a failed read never trusts more.
func (c *rootsCache) load() (*x509.CertPool, error) {
	c.Lock()
	defer c.Unlock()
	// Taken before the read, so a change during it is seen by the next call.
	stamp := rootsStamp(osCertFiles, osCertDirs)
	if c.pool != nil && stamp == c.stamp {
		return c.pool, nil
	}
	pool, err := loadRoots(osCertFiles, osCertDirs)
	c.stamp, c.pool = stamp, pool
	return pool, err
}

// rootsStamp changes with every file loadRoots reads that is added, removed, replaced, or written.
func rootsStamp(files, dirs []string) string {
	var stamp strings.Builder
	add := func(path string) {
		var st syscall.Stat_t
		if err := syscall.Stat(path, &st); err != nil {
			fmt.Fprintln(&stamp, path, err)
			return
		}
		fmt.Fprintln(&stamp, path, st.Dev, st.Ino, st.Size, st.Mtim, st.Ctim)
	}
	for _, file := range files {
		add(file)
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			fmt.Fprintln(&stamp, dir, err)
		}
		for _, entry := range entries {
			add(filepath.Join(dir, entry.Name()))
		}
	}
	return stamp.String()
}

// passing reports a failed read that may succeed a moment later.
func passing(err error) bool {
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE) || errors.Is(err, syscall.ENOMEM) ||
		errors.Is(err, syscall.EIO)
}

// loadRoots reads certificates the way crypto/x509 does on Linux, from the first of files that can be read
// and every file in dirs, but never from SSL_CERT_FILE or SSL_CERT_DIR: a secret of an encrypted vault
// trusts the operating system's certificates and those of its service only.
func loadRoots(files, dirs []string) (*x509.CertPool, error) {
	roots := x509.NewCertPool()
	found := false
	var firstErr error
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err == nil {
			found = roots.AppendCertsFromPEM(data)
			break
		}
		if passing(err) {
			return nil, err
		}
		if firstErr == nil && !os.IsNotExist(err) {
			firstErr = err
		}
	}
	for _, dir := range dirs {
		added, err := loadDir(roots, dir)
		if passing(err) {
			return nil, err
		}
		if firstErr == nil && err != nil && !os.IsNotExist(err) {
			firstErr = err
		}
		found = found || added
	}
	if firstErr != nil && !found {
		return nil, firstErr
	}
	return roots, nil
}

// loadDir adds the certificates of every file in dir to roots. It fails where dir cannot be listed or a read
// may succeed a moment later.
func loadDir(roots *x509.CertPool, dir string) (added bool, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if sameDirSymlink(dir, entry) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if passing(err) {
			return false, err
		}
		if err == nil {
			added = roots.AppendCertsFromPEM(data) || added
		}
	}
	return added, nil
}

// sameDirSymlink reports a link to another file of dir, such as a hash name, which is read under its own name.
func sameDirSymlink(dir string, entry fs.DirEntry) bool {
	if entry.Type()&fs.ModeSymlink == 0 {
		return false
	}
	target, err := os.Readlink(filepath.Join(dir, entry.Name()))
	return err == nil && !strings.Contains(target, "/")
}

// envRootsSet reports whether the environment names certificates that crypto/x509 trusts in place of the
// operating system's.
func envRootsSet() bool { return os.Getenv("SSL_CERT_FILE") != "" || os.Getenv("SSL_CERT_DIR") != "" }
