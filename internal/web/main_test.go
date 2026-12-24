package web

import (
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// TestMain lowers the scrypt work factor for every vault and encrypted export the tests create; the real one
// costs seconds per passphrase.
//
// A vault process is a second copy of the running program, so a test that got as far as starting one would run
// the whole suite again. That copy ends at once instead.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "vault" {
		os.Exit(1)
	}
	vault.LowerWorkFactorForTests()
	os.Exit(m.Run())
}
