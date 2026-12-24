//go:build linux || darwin

package vaultproc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// An approval over all connections goes through up to the size of one message; the next connection fails it
// with the number of connections, and the process took nothing.
func TestRequestsOverAllConnectionsTellTheirLimit(t *testing.T) {
	tv := newTestVault(t)
	token, err := tv.vault.CreateToken("agent", []string{"wiki"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, client := tv.serve(t, ServerOptions{Tokens: true})
	scopes := func(n int) []vault.Scope {
		out := []vault.Scope{tv.scope}
		for i := 1; i < n; i++ {
			scope := tv.scope
			scope.Connection, scope.Credential = fmt.Sprintf("wiki-%04d", i), "not-stored"
			out = append(out, scope)
		}
		return out
	}
	size := func(n int) int {
		return messageSize(opApproveToken, tokenRequest{Token: token.Value, Scopes: scopes(n)})
	}
	approve := func(n int) error {
		_, _, err := client.ApproveWithToken(withTimeout(t), token.Value, scopes(n), nil, nil, nil)
		return err
	}
	fits := 1
	for size(fits+1) <= kitvaultproc.MaxMessage {
		fits++
	}
	if err := approve(fits); err != nil {
		t.Fatalf("with %d connections = %v, want it to go through", fits, err)
	}
	err = approve(fits + 1)
	var tooMany *TooManyConnectionsError
	if !errors.As(err, &tooMany) || tooMany.Connections != fits+1 || !errors.Is(err, kitvaultproc.ErrTooLarge) {
		t.Fatalf("with %d connections = %v, want *TooManyConnectionsError", fits+1, err)
	}
}
