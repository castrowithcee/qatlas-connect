//go:build e2e

package vaultproc

import "os"

// A program built for the end-to-end tests uses the home directory of the test, never the user's own. Its vault
// process, which runs the calls, also keeps the name of the certificate that stands in for one of the system's
// (see e2e_trust_linux.go in the root package).
func init() {
	homeDirectory = os.UserHomeDir
	keptPrefix = "QATLAS_E2E_OS_CA_FILE="
}
