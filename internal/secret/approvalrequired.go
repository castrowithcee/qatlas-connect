package secret

import (
	"fmt"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// ApprovalRequiredError reports that the encrypted vault does not hand the secret of a vault credential to
// the connection asking for it: the connection was never approved, or its endpoint, provider, permissions,
// targets, tools list, or the credential entry changed since it was. Nothing was read or handed out. It is a
// state only a person can change, by approving the connection as it is now; an agent cannot.
//
// Connection is empty only for an access that named no connection at all, which is refused the same way.
type ApprovalRequiredError struct {
	Connection string
	Credential string
	// Missing reports that the vault holds no approvals at all (see vault.Vault.ApprovalsMissing), so the
	// connections approved before have to be approved again.
	Missing bool
	// OwnOutside is the connection's own credential when Credential is a forward credential and the own one is
	// not in the vault. Such a connection cannot be approved before its own credential is in the vault too.
	OwnOutside string
}

func (e *ApprovalRequiredError) Error() string {
	if e.OwnOutside != "" {
		return fmt.Sprintf("the vault hands the secret of %s only to a connection whose own credential is in the "+
			"vault too, and connection %s reads its own credential %s from elsewhere",
			e.Credential, e.Connection, e.OwnOutside)
	}
	var msg string
	if e.Connection == "" {
		msg = fmt.Sprintf("the vault hands the secret of %s only to an approved connection, and this access "+
			"names none", e.Credential)
	} else {
		msg = fmt.Sprintf("connection %s is not approved to read its vault credential %s as it is configured now",
			e.Connection, e.Credential)
	}
	if e.Missing {
		msg += "; the vault holds no approvals since it moved to a post-quantum key, so every connection that " +
			"reads a vault credential has to be approved again"
	}
	return msg
}

func (e *ApprovalRequiredError) Unwrap() error { return vault.ErrApprovalRequired }

// refusal is the ApprovalRequiredError of connection for credential in r's vault.
func (r *Resolver) refusal(connection, credential string) *ApprovalRequiredError {
	refused := &ApprovalRequiredError{Connection: connection, Credential: credential}
	if r.vault != nil {
		refused.Missing, _ = r.vault.ApprovalsMissing()
	}
	return refused
}

// refusalForward is refusal for a credential that need not be the connection's own; ownOutside is what
// ownOutsideVault gives for the connection.
func (r *Resolver) refusalForward(connection, credential, ownOutside string) *ApprovalRequiredError {
	refused := r.refusal(connection, credential)
	if credential != ownOutside {
		refused.OwnOutside = ownOutside
	}
	return refused
}

// ownOutsideVault returns the name of the connection's own credential when it is not of type vault, else "".
func ownOutsideVault(resolved *config.Resolved) string {
	if resolved.Secrets.Type == config.CredentialTypeVault {
		return ""
	}
	return resolved.Credential
}
