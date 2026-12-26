// Package release names the files, signature, and trusted keys of a qconnect release. The
// checks themselves are those of the kit's release package.
package release

import (
	"fmt"
	"strings"

	kitrelease "github.com/castrowithcee/qatlas-kit/release"
	"golang.org/x/crypto/ssh"
)

const (
	// Namespace is the SSHSIG namespace of the signature a release is verified with, published as
	// SignatureAsset.
	Namespace = "qatlas-connect-release"
	// SignatureAsset is the release file that holds the signature under Namespace.
	SignatureAsset = "checksums.txt.qconnect.sig"

	// LastLegacyVersion is the newest release under the program's former name. It and every release before
	// it, prereleases of it included, are refused.
	LastLegacyVersion = "v2.2.0"

	programName = "qconnect"
	// ManpageFile is the manual page's path inside an archive.
	ManpageFile = "share/man/man1/" + programName + ".1"
)

// trustedKeyLines lists the public keys that may sign a release, in authorized_keys format. A successor
// key is added one release before a rotation so that installed programs already trust it. The list is
// fixed at build time: nothing at run time extends or replaces it. It must match
// .github/release-allowed-signers.
var trustedKeyLines = []string{
	"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJ6euNyMyw+0rV5TVSa24o374+wDn75ueHvdYAGZnEv5",
}

// extraKeyLines is set at build time only (-ldflags -X) to trust further keys, one authorized_keys line
// per line, so that end-to-end tests can run real binaries against test releases.
var extraKeyLines string

// TrustedKeys returns the compiled-in public keys that may sign a release.
func TrustedKeys() []ssh.PublicKey {
	lines := append([]string(nil), trustedKeyLines...)
	for _, line := range strings.Split(extraKeyLines, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	keys := make([]ssh.PublicKey, 0, len(lines))
	for _, line := range lines {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			panic("release: invalid compiled-in public key: " + err.Error())
		}
		keys = append(keys, key)
	}
	return keys
}

// BeforeRename reports that v is a release under the former name, which is refused.
func BeforeRename(v Version) bool {
	last, err := ParseVersion(LastLegacyVersion)
	if err != nil {
		panic(err)
	}
	return v.Compare(last) <= 0
}

// ArchiveName is the name of the archive of version for goos and goarch: a .zip for Windows, else a .tar.gz.
func ArchiveName(version, goos, goarch string) string {
	extension := ".tar.gz"
	if goos == "windows" {
		extension = ".zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s%s", programName, version, goos, goarch, extension)
}

// ProgramFile is the program's path inside an archive for goos.
func ProgramFile(goos string) string {
	if goos == "windows" {
		return "bin/" + programName + ".exe"
	}
	return "bin/" + programName
}

// ParseArchiveName reads the version and platform an archive name stands for. A name is only accepted in
// the exact form ArchiveName gives, for a version after LastLegacyVersion.
func ParseArchiveName(name string) (version, goos string, err error) {
	parts := strings.SplitN(name, "_", 4)
	if len(parts) == 4 {
		version, goos = parts[1], parts[2]
		goarch, _, _ := strings.Cut(parts[3], ".")
		v, err := ParseVersion(version)
		if err == nil && !BeforeRename(v) && ArchiveName(version, goos, goarch) == name {
			return version, goos, nil
		}
	}
	return "", "", fmt.Errorf("%q is not a release archive name", name)
}

// VerifyRelease checks that signature is a valid signature under Namespace over checksums for the release
// archiveName belongs to.
func VerifyRelease(checksums, signature []byte, archiveName string, keys []ssh.PublicKey) error {
	if _, _, err := ParseArchiveName(archiveName); err != nil {
		return err
	}
	return kitrelease.VerifyChecksums(checksums, signature, Namespace, keys)
}

// ChecksumFor returns the lowercase hex SHA-256 that checksums lists for archiveName. The caller
// verifies checksums with VerifyRelease first.
func ChecksumFor(checksums []byte, archiveName string) (string, error) {
	return kitrelease.ChecksumFor(checksums, archiveName)
}

// ProgramSHA256 returns the lowercase hex SHA-256 of the program inside a release archive, at the place
// ProgramFile names for the platform in archiveName (see ParseArchiveName).
func ProgramSHA256(archiveName string, archive []byte) (string, error) {
	_, goos, err := ParseArchiveName(archiveName)
	if err != nil {
		return "", err
	}
	return kitrelease.ProgramSHA256(archiveName, archive, ProgramFile(goos))
}
