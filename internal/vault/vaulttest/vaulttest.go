// Package vaulttest writes vaults for tests in states no command produces any more.
package vaulttest

import (
	"errors"
	"path/filepath"
	"testing"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// Unencrypted writes the empty unencrypted vault an earlier release could create below dir, the directory
// holding config.yaml, and returns dir. A vault that exists already stays as it is.
func Unencrypted(tb testing.TB, dir string) string {
	tb.Helper()
	v, err := kitvault.New(kitvault.Options{
		Dir: filepath.Join(dir, "vault"),
		Files: kitvault.Files{
			Key: "key.age", Bridge: "bridge.age", PreviousKey: "previous.age", Recipient: "recipient",
			Document: "secrets.age", Pending: "pending", Plain: "secrets.json",
		},
		Schemas: []int{1},
	})
	if err == nil {
		err = v.CreateUnencrypted([]byte(`{"schema":1}`))
	}
	if err != nil && !errors.Is(err, kitvault.ErrExists) {
		tb.Fatal(err)
	}
	return dir
}
