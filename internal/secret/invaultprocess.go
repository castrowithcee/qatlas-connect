package secret

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// ForCall returns the resolver of one tool call that runs in the vault process of the vault below dir. It reads
// neither the environment nor the system credential store, holds no key, and delivers through held the values
// of the first connection it is bound to alone, and those its caller sent (see TakeValues).
func ForCall(dir string, held *vaultproc.CallSecrets, red *redact.Redactor) *Resolver {
	r := NewWith(nil, nil, NewFile(filepath.Join(dir, FileName)), red).WithVault(vault.New(dir), nil)
	r.held = held
	return r
}

// fromProcess is fromVault for a vault a vault process holds; asked is false where none does. A resolver in that process
// (see ForCall) gets the secret. Any other one learns only whether there is one, which suffices with presence and is a
// *VaultLockedError without: this process has no secret of a vault it does not hold unlocked itself.
func (r *Resolver) fromProcess(ctx context.Context, credential, role string, presence bool) (value string, found,
	asked bool, err error) {
	client := r.processClient()
	if r.held == nil && client == nil {
		return "", false, false, nil
	}
	scope, bound := scopeFrom(ctx)
	outside := ownOutsideFrom(ctx)
	if !bound || !scope.Releases(credential, role) {
		return "", false, true, r.refusalForward(scope.Connection, credential, outside)
	}
	if r.held != nil {
		value, found, err = r.held.Get(ctx, credential, role, scope)
	} else {
		// The client sends nothing, not even the credential name, before the process proved that it holds this
		// vault's key. Every call is a connection of its own, so a process started or locked after this resolver was
		// built is found as it is now.
		found, err = client.Holds(ctx, credential, role, scope)
	}
	switch {
	case errors.Is(err, vaultproc.ErrNotRunning):
		return "", false, false, nil
	case errors.Is(err, vault.ErrApprovalRequired):
		return "", false, true, r.refusalForward(scope.Connection, credential, outside)
	case err != nil:
		return "", false, true, &VaultProcessError{Credential: credential, Role: role, Err: err}
	case r.held != nil, presence, !found:
		return value, found, true, nil
	case outside != "" && outside != credential:
		// Its own credential left the vault without its entry there, so the approval given before still fits.
		return "", false, true, r.refusalForward(scope.Connection, credential, outside)
	}
	return "", false, true, &VaultLockedError{Credential: credential, Role: role}
}

// RunsInVaultProcess reports whether a tool call of the connection resolved describes, which names the forward
// credentials refs, runs in the vault process instead of this one: its credential is of type vault, this process
// does not hold that vault unlocked but a vault process can, and the call needs a secret of it. Variables that
// deliver every role of the credential keep it here, unless it forwards a secret of the vault.
func (r *Resolver) RunsInVaultProcess(resolved *config.Resolved, refs []string) bool {
	if r == nil || resolved.Secrets.Type != config.CredentialTypeVault {
		return false
	}
	forwards := slices.ContainsFunc(refs, func(ref string) bool {
		return resolved.Forward[ref].Type == config.CredentialTypeVault
	})
	return (forwards || !r.fromVariablesAlone(resolved)) && r.processClient() != nil
}

// CallerValues are the secrets a tool call brings to the vault process, because only its caller has them.
type CallerValues struct {
	// Own holds by role what variables set for the connection's own credential.
	Own map[string]string `json:"own,omitempty"`
	// Forwarded holds by field the forward credentials of the call that lie in the system credential store.
	Forwarded map[string]map[string]string `json:"forwarded,omitempty"`
}

// VariableValues returns by role what variables set for the credential of the connection resolved describes.
func (r *Resolver) VariableValues(resolved *config.Resolved) map[string]string {
	values := map[string]string{}
	for _, role := range resolved.SecretRoles {
		if value := r.env(EnvName(resolved.Credential, resolved.Secrets, role)); value != "" {
			values[role] = value
		}
	}
	return values
}

var errForeignValue = errors.New("the tool call brings a secret value that its connection does not take from a caller")

// TakeValues makes r, a resolver of ForCall, deliver values in place of a variable and of the system credential
// store. It refuses a value for any role but those of the connection's own credential, and for any forward
// credential but one of the system credential store that the call names in refs. Taking a value approves nothing;
// see allowFromCaller.
func (r *Resolver) TakeValues(resolved *config.Resolved, refs []string, values CallerValues) error {
	variables, store := map[string]string{}, NewMemoryStore()
	for role, value := range values.Own {
		if value == "" || !slices.Contains(resolved.SecretRoles, role) {
			return errForeignValue
		}
		variables[EnvName(resolved.Credential, resolved.Secrets, role)] = value
	}
	for name, fields := range values.Forwarded {
		entry := resolved.Forward[name]
		if entry.Type != config.CredentialTypeKeyring || !slices.Contains(refs, name) {
			return errForeignValue
		}
		for field, value := range fields {
			if value == "" || !slices.Contains(entry.Fields, field) {
				return errForeignValue
			}
			_ = store.Set(StoreKey(name, field), value) // fails only after Fail
		}
	}
	r.WithStore(store).env = func(name string) string { return variables[name] }
	return nil
}

// fromVariable delivers the value a variable holds, or in the vault process one the caller sent in its place.
func (r *Resolver) fromVariable(ctx context.Context, credential, role, value string, checked []string) (Value, error) {
	if err := r.allowFromCaller(ctx, credential, role); err != nil {
		return Value{}, err
	}
	delivered := r.deliver(ctx, role, value, SourceEnv, false, checked)
	delivered.FromCaller = r.held != nil
	return delivered, nil
}

// allowFromCaller refuses in the vault process a value the caller sent, unless the vault approved the connection
// of the call as it is now, the way fromVault refuses one of the vault. Outside it nothing is refused.
func (r *Resolver) allowFromCaller(ctx context.Context, credential, role string) error {
	if r.held == nil {
		return nil
	}
	scope, bound := scopeFrom(ctx)
	if !bound || !scope.Releases(credential, role) {
		return r.refusal(scope.Connection, credential)
	}
	switch err := r.held.Approved(ctx, scope); {
	case err == nil:
		return nil
	case errors.Is(err, vault.ErrApprovalRequired):
		return r.refusal(scope.Connection, credential)
	case errors.Is(err, vaultproc.ErrNotRunning):
		return &VaultLockedError{Credential: credential, Role: role}
	default:
		return &VaultProcessError{Credential: credential, Role: role, Err: err}
	}
}

// LockedFor is the error of a tool call of the connection resolved describes that ends because the vault is locked.
func LockedFor(resolved *config.Resolved) *VaultLockedError {
	locked := &VaultLockedError{Credential: resolved.Credential}
	if len(resolved.SecretRoles) > 0 {
		locked.Role = resolved.SecretRoles[0]
	}
	return locked
}

// notHeldError is the VaultLockedError of a call that found no vault process to run it.
type notHeldError struct{ *VaultLockedError }

func (e *notHeldError) Unwrap() error { return e.VaultLockedError }

// NotHeld reports whether err says that no vault process held the vault when a call was to run there. A process that
// locked while the call waited is none: whoever locks the vault ends the calls that wait for it.
func NotHeld(err error) bool { return errors.As(err, new(*notHeldError)) }

// InvokeInVaultProcess runs call, a tool call of the connection resolved describes, in the vault process; see
// vaultproc.Client.Invoke for what an Answer means. A vault process that cannot be reached is told like one that
// cannot deliver the secret.
func (r *Resolver) InvokeInVaultProcess(ctx context.Context, resolved *config.Resolved,
	call vaultproc.Invocation) (*vaultproc.Answer, error) {
	client := r.processClient()
	if client == nil {
		return nil, &notHeldError{LockedFor(resolved)}
	}
	answer, err := client.Invoke(ctx, call)
	switch {
	case err == nil, answer != nil, errors.Is(err, vaultproc.ErrBusy), errors.Is(err, vaultproc.ErrUpdatedBeforeCall):
		return answer, err
	case errors.Is(err, vaultproc.ErrLockedBeforeCall):
		return nil, LockedFor(resolved)
	case errors.Is(err, vaultproc.ErrNotRunning):
		return nil, &notHeldError{LockedFor(resolved)}
	}
	locked := LockedFor(resolved)
	return nil, &VaultProcessError{Credential: locked.Credential, Role: locked.Role, Err: err}
}
