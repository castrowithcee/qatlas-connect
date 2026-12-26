package secret

import (
	"context"
	"crypto/x509"
	"slices"
	"sync/atomic"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

type toolCallKey struct{}

// WithoutPassphrasePrompt marks ctx as a tool call. Reading a secret for it never asks for the vault's
// passphrase, also at a terminal: the calling process is not guarded against other programs of the user.
func WithoutPassphrasePrompt(ctx context.Context) context.Context {
	return context.WithValue(ctx, toolCallKey{}, true)
}

// scopeKey marks the connection a request resolves its secrets for.
type scopeKey struct{}

// binding is what ForConnection binds a request to: the scope the vault checks it against, and what the
// clients that send the connection's secrets may trust.
type binding struct {
	scope vault.Scope
	roots []*x509.Certificate
	// identifiers is the roles of the connection's provider that are plain user identifiers.
	identifiers []string
	// ownOutside is the connection's own credential when it is not in the vault (see ownOutsideVault).
	ownOutside string
	// sealed is set once a secret of an encrypted vault was handed out for the request.
	sealed atomic.Bool
}

func bindingOf(resolved *config.Resolved) *binding {
	// Certificates that do not parse make the connection faulty; none of them is trusted.
	roots, _ := config.ParseCACertificates(resolved.CACertificates)
	return &binding{scope: ScopeOf(resolved), roots: roots, identifiers: resolved.Identifiers,
		ownOutside: ownOutsideVault(resolved)}
}

func bindingFrom(ctx context.Context) *binding {
	b, _ := ctx.Value(scopeKey{}).(*binding)
	return b
}

func scopeFrom(ctx context.Context) (vault.Scope, bool) {
	if b := bindingFrom(ctx); b != nil {
		return b.scope, true
	}
	return vault.Scope{}, false
}

func ownOutsideFrom(ctx context.Context) string {
	if b := bindingFrom(ctx); b != nil {
		return b.ownOutside
	}
	return ""
}

// markSealed records that a secret of an encrypted vault was handed out for the request ctx is bound to.
func markSealed(ctx context.Context) {
	if b := bindingFrom(ctx); b != nil {
		b.sealed.Store(true)
	}
}

// Sealed reports whether a secret of an encrypted vault was handed out for the request ctx is bound to (see
// ForConnection), its own or one it forwards. Such a request trusts no certificate the environment names.
func Sealed(ctx context.Context) bool {
	b := bindingFrom(ctx)
	return b != nil && b.sealed.Load()
}

// ServiceRoots returns the addresses of the service of the connection ctx is bound to, its base URL and every
// further one, and the CA certificates the service trusts for them besides the operating system's; both are
// empty for an unbound ctx.
func ServiceRoots(ctx context.Context) (addresses []string, roots []*x509.Certificate) {
	b := bindingFrom(ctx)
	if b == nil {
		return nil, nil
	}
	for _, address := range b.scope.AllAddresses() {
		if address.Address != "" {
			addresses = append(addresses, address.Address)
		}
	}
	return addresses, b.roots
}

// AddressesOf returns the addresses of a service as a scope holds them.
func AddressesOf(addresses []config.ServiceAddress) []vault.ServiceAddress {
	var out []vault.ServiceAddress
	for _, address := range addresses {
		out = append(out, vault.ServiceAddress{Purpose: address.Purpose, Address: address.URL})
	}
	return out
}

// FromEncryptedVault marks every value r delivers as a secret of the encrypted vault v, for a resolver whose
// values were read from it before it was built. r reads the settings of v and nothing else of it.
func (r *Resolver) FromEncryptedVault(v *vault.Vault) *Resolver {
	r.encrypted, r.origin = true, v
	return r
}

// registerFor registers value with the redactor, unless role is declared a plain user identifier by the
// provider of the connection ctx is bound to. An unbound ctx knows no such declaration, so its values are
// always registered.
func (r *Resolver) registerFor(ctx context.Context, role, value string) {
	if b := bindingFrom(ctx); b != nil && slices.Contains(b.identifiers, role) {
		return
	}
	r.register(value)
}
