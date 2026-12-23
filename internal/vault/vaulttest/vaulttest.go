// Package vaulttest writes vaults for tests in states no command produces any more.
package vaulttest

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	kitvault "github.com/castrowithcee/qatlas-kit/vault"
)

// Secret is one role of one credential in the vault Unencrypted writes.
type Secret struct{ Credential, Role, Value string }

// Unencrypted writes the unencrypted vault an earlier release could create below dir, the directory holding
// config.yaml, with secrets in it, and returns dir. A vault that exists already stays as it is.
func Unencrypted(tb testing.TB, dir string, secrets ...Secret) string {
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
		err = v.CreateUnencrypted(document(tb, secrets))
	}
	if err != nil && !errors.Is(err, kitvault.ErrExists) {
		tb.Fatal(err)
	}
	return dir
}

func document(tb testing.TB, secrets []Secret) []byte {
	tb.Helper()
	type entry struct {
		ID    string            `json:"id"`
		Name  string            `json:"name"`
		Roles map[string]string `json:"roles"`
	}
	entries := map[string]entry{}
	for _, s := range secrets {
		id := fmt.Sprintf("%x", s.Credential)
		if _, ok := entries[id]; !ok {
			entries[id] = entry{ID: id, Name: s.Credential, Roles: map[string]string{}}
		}
		entries[id].Roles[s.Role] = s.Value
	}
	data, err := json.Marshal(map[string]any{"schema": 1, "entries": entries})
	if err != nil {
		tb.Fatal(err)
	}
	return data
}
