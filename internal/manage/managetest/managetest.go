// Package managetest gives tests of the management surfaces what they need to call the core.
package managetest

import (
	"os"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// scratchProof passes the core's own check, on an empty vault made only for it.
var scratchProof = sync.OnceValues(func() (manage.AdminProof, error) {
	dir, err := os.MkdirTemp("", "managetest-")
	if err != nil {
		return manage.AdminProof{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return manage.CreateVault(vault.New(dir), "synthetic-managetest-passphrase")
})

// Proof returns an admin proof for a test that is not about how a person gets one.
func Proof(tb testing.TB) manage.AdminProof {
	tb.Helper()
	proof, err := scratchProof()
	if err != nil {
		tb.Fatal(err)
	}
	return proof
}
