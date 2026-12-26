package secret

import (
	"context"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

type vaultConnectionKey struct{}

// ForConnection is the package's ForConnection for a request that runs with the secrets of r. It also marks a
// connection whose credential lies in an encrypted vault (see VaultConnection), which holds for the requests
// that send no secret too. One whose secrets all come from environment variables never reaches the vault and
// is not marked; neither is any with a nil r. The request follows the settings of the vault of r (see
// VaultSettings). For a tool call that runs in the vault process it also decides whose secrets the call gets (see
// ForCall).
func (r *Resolver) ForConnection(ctx context.Context, resolved *config.Resolved) context.Context {
	if r != nil && r.held != nil {
		r.held.Bind(ScopeOf(resolved))
	}
	marked := false
	if r != nil && r.vault != nil && resolved.Secrets.Type == config.CredentialTypeVault &&
		!r.fromVariablesAlone(resolved) {
		// A state that cannot be told counts as encrypted, the stricter of the two.
		state, err := r.vault.State()
		marked = err != nil || state == vault.StateLocked || state == vault.StateUnlocked
	}
	return context.WithValue(ForConnection(r.withSettings(ctx), resolved), vaultConnectionKey{}, marked)
}

// VaultConnection reports whether ctx is bound to a connection whose credential lies in an encrypted vault.
// Its requests trust no certificate the environment names.
func VaultConnection(ctx context.Context) bool {
	marked, _ := ctx.Value(vaultConnectionKey{}).(bool)
	return marked
}
