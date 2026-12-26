package secret

import (
	"context"
	"sync"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

type vaultSettingsKey struct{}

// WithVaultSettings returns ctx whose requests follow the settings of v, for a request that runs outside a
// connection (see Resolver.ForConnection).
func WithVaultSettings(ctx context.Context, v *vault.Vault) context.Context {
	return withVaultSettings(ctx, func() vault.Settings {
		settings, _ := vault.EffectiveSettings(v) // with an error come the safe settings
		return settings
	})
}

// withVaultSettings reads the settings at the first request that asks for them, since most never do.
func withVaultSettings(ctx context.Context, read func() vault.Settings) context.Context {
	return context.WithValue(ctx, vaultSettingsKey{}, sync.OnceValue(read))
}

// VaultSettings returns the settings of the vault the secrets of the request ctx come from, read by this process
// from the vault itself. They are the safe ones where the vault cannot tell them or nothing says which vault it is.
func VaultSettings(ctx context.Context) vault.Settings {
	if read, ok := ctx.Value(vaultSettingsKey{}).(func() vault.Settings); ok {
		return read()
	}
	return vault.SafeSettings()
}

// withSettings is WithVaultSettings for the vault the secrets of r come from.
func (r *Resolver) withSettings(ctx context.Context) context.Context {
	switch {
	case r == nil:
		return ctx
	case r.held != nil:
		return withVaultSettings(ctx, r.held.RequestSettings)
	case r.encrypted:
		return WithVaultSettings(ctx, r.origin)
	}
	return WithVaultSettings(ctx, r.vault)
}
