//go:build e2e

package vaultproc

import "os"

// A program built for the end-to-end tests uses the home directory of the test, never the user's own.
func init() { homeDirectory = os.UserHomeDir }
