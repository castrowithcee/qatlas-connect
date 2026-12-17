package provider

import (
	"crypto/x509"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// osRoots returns the operating system's certificates, read once per process.
var osRoots = sync.OnceValues(func() (*x509.CertPool, error) { return loadRoots(osCertFiles, osCertDirs) })

// loadRoots reads certificates the way crypto/x509 does on Linux, from the first of files that can be read
// and every file in dirs, but never from SSL_CERT_FILE or SSL_CERT_DIR: whoever starts this program can set
// them, so they must not decide whom a secret of an encrypted vault is sent to.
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
		if firstErr == nil && !os.IsNotExist(err) {
			firstErr = err
		}
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if firstErr == nil && !os.IsNotExist(err) {
				firstErr = err
			}
			continue
		}
		for _, entry := range entries {
			if sameDirSymlink(dir, entry) {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(dir, entry.Name())); err == nil {
				found = roots.AppendCertsFromPEM(data) || found
			}
		}
	}
	if firstErr != nil && !found {
		return nil, firstErr
	}
	return roots, nil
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
