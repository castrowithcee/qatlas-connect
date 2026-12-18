//go:build linux || darwin

package vaultproc

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitvaultproc "github.com/castrowithcee/qatlas-kit/vaultproc"
)

// A request over all connections goes through up to the size of one message; the next connection fails it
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
	bindings := func(n int) vault.Bindings {
		b := vault.Bindings{IDs: tv.snap.Bindings.IDs, Approvals: map[string]string{}}
		for i := range n {
			b.Approvals[fmt.Sprintf("wiki-%04d", i)] = strings.Repeat("a", 64)
		}
		return b
	}
	for _, tc := range []struct {
		name string
		size func(n int) int
		call func(n int) error
	}{
		{"approve", func(n int) int {
			return messageSize(opApproveToken, tokenRequest{Token: token.Value, Scopes: scopes(n)})
		}, func(n int) error {
			_, _, err := client.ApproveWithToken(withTimeout(t), token.Value, scopes(n), nil, nil, nil)
			return err
		}},
		{"bind", func(n int) int {
			b := bindings(n)
			return messageSize(opBind, bindRequest{Bindings: &b})
		}, func(n int) error { return client.Bind(withTimeout(t), bindings(n)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fits := 1
			for tc.size(fits+1) <= kitvaultproc.MaxMessage {
				fits++
			}
			if err := tc.call(fits); err != nil {
				t.Fatalf("with %d connections = %v, want it to go through", fits, err)
			}
			err := tc.call(fits + 1)
			var tooMany *TooManyConnectionsError
			if !errors.As(err, &tooMany) || tooMany.Connections != fits+1 || !errors.Is(err, kitvaultproc.ErrTooLarge) {
				t.Fatalf("with %d connections = %v, want *TooManyConnectionsError", fits+1, err)
			}
		})
	}
}

// Bindings that do not fit leave the process with those it had.
func TestBindOverTheLimitChangesNothing(t *testing.T) {
	tv := newTestVault(t)
	_, client := tv.serve(t, ServerOptions{})
	b := vault.Bindings{IDs: map[string]string{}, Approvals: map[string]string{}}
	for i := range 2000 {
		b.Approvals[fmt.Sprintf("wiki-%04d", i)] = strings.Repeat("a", 64)
	}
	if err := client.Bind(withTimeout(t), b); !errors.As(err, new(*TooManyConnectionsError)) {
		t.Fatalf("Bind() = %v, want *TooManyConnectionsError", err)
	}
	if err := client.Check(withTimeout(t), tv.scope); err != nil {
		t.Errorf("Check() after a refused Bind() = %v, want the approval the process had", err)
	}
}

// Without a vault process a request over the limit is no different from any other.
func TestBindOverTheLimitWithoutAProcess(t *testing.T) {
	tv := newTestVault(t)
	b := vault.Bindings{Approvals: map[string]string{"wiki": strings.Repeat("a", kitvaultproc.MaxMessage)}}
	if err := tv.client(t).Bind(withTimeout(t), b); !errors.Is(err, ErrNotRunning) {
		t.Errorf("Bind() = %v, want ErrNotRunning", err)
	}
}
