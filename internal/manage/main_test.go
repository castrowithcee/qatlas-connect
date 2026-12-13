package manage

import (
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// TestMain lowers the scrypt work factor for every vault and encrypted export the tests create; the real one
// costs seconds per passphrase.
func TestMain(m *testing.M) {
	vault.LowerWorkFactorForTests()
	os.Exit(m.Run())
}
