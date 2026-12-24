package secret

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// BeginRenewal comes before a renewal reads the refresh token of credential to redeem it. In a vault process it
// waits until the process it took the vault over from is done with that token; elsewhere it does nothing. The
// renewal runs with the context it returns and calls end once the rotated token is stored.
func (r *Resolver) BeginRenewal(ctx context.Context, credential string, cred config.Credential) (_ context.Context,
	end func(), err error) {
	if r.held == nil {
		return ctx, func() {}, nil
	}
	return r.held.BeginRenewal(ctx, renewalName(credential, cred))
}

// HasToken says that the call of r has the access token it needs, so a vault process that takes over may renew it.
func (r *Resolver) HasToken() {
	if r.held != nil {
		r.held.HasToken()
	}
}

// TakeSecrets makes a tool call in the vault process, of the connection resolved describes, last through a handover;
// see vaultproc.CallSecrets.Take. The handler of the call must not run after an error.
func (r *Resolver) TakeSecrets(resolved *config.Resolved) error {
	if r.held == nil {
		return nil
	}
	return r.held.Take(renewalName(resolved.Credential, resolved.Secrets))
}

// renewalName names a credential to another vault process, which may be of another release, so it stays. The id
// outlasts a rename, and a checksum fits whatever the length of the name.
func renewalName(credential string, cred config.Credential) string {
	name := "id\x00" + cred.ID
	if cred.ID == "" {
		name = "name\x00" + credential
	}
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])
}
