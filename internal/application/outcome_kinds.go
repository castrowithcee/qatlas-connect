package application

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"reflect"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/output"
)

// errorTypes are the error types an outcome carries with their fields, keyed by the kind that names them.
// Every field is exported and at most one of them is an error, the cause.
var errorTypes = typesByKind(
	&UnknownOperationError{}, &ConnectionAmbiguousError{}, &ConnectionSelectionError{},
	&ConfirmationRequiredError{}, &SecretRefNotAllowedError{}, &PolicyDeniedError{},
	&InvalidProviderResponseError{}, &AdminRequiredError{}, &PanicError{},
	&accessrequest.BlockedError{},
	&capability.UnknownConnectionError{}, &capability.UnsupportedError{},
	&config.NotFoundError{}, &config.InvalidError{}, &config.SelectionError{},
	&localfile.PathError{}, &localfile.RangeError{}, &localfile.IntegrityError{},
	&output.ProjectionError{}, &output.UnsupportedValueError{},
	&provider.Error{}, &provider.InvalidRequestError{}, &provider.RedirectRefused{},
	&secret.MissingSecretError{}, &secret.PermissionError{}, &secret.VaultLockedError{},
	&secret.VaultProcessError{}, &secret.ApprovalRequiredError{},
	&vault.PermissionError{},
	&vaultproc.PeerError{}, &vaultproc.PathTooLongError{}, &vaultproc.TooManyConnectionsError{},
)

func typesByKind(samples ...error) map[string]reflect.Type {
	types := make(map[string]reflect.Type, len(samples))
	for _, sample := range samples {
		typ := reflect.TypeOf(sample).Elem()
		types[typ.String()] = typ
	}
	return types
}

// sentinel is an error that callers recognize by its identity.
type sentinel struct {
	name string
	err  error
}

var sentinels = []sentinel{
	{"context.Canceled", context.Canceled},
	{"context.DeadlineExceeded", context.DeadlineExceeded},
	{"errors.ErrUnsupported", errors.ErrUnsupported},
	{"fs.ErrExist", fs.ErrExist},
	{"fs.ErrNotExist", fs.ErrNotExist},
	{"fs.ErrPermission", fs.ErrPermission},
	{"io.EOF", io.EOF},
	{"io.ErrUnexpectedEOF", io.ErrUnexpectedEOF},

	{"capability.ErrSecretRefNotReleased", capability.ErrSecretRefNotReleased},
	{"localfile.ErrNoOpener", localfile.ErrNoOpener},
	{"localfile.ErrOverwriteNeedsConfirmation", localfile.ErrOverwriteNeedsConfirmation},

	{"secret.ErrDisabled", secret.ErrDisabled},
	{"secret.ErrLocked", secret.ErrLocked},
	{"secret.ErrNoEntry", secret.ErrNoEntry},
	{"secret.ErrTimedOut", secret.ErrTimedOut},
	{"secret.ErrUnavailable", secret.ErrUnavailable},

	{"vault.ErrApprovalRequired", vault.ErrApprovalRequired},
	{"vault.ErrApprovalsTampered", vault.ErrApprovalsTampered},
	{"vault.ErrEmptyPassphrase", vault.ErrEmptyPassphrase},
	{"vault.ErrNoPassphrase", vault.ErrNoPassphrase},
	{"vault.ErrNoTerminal", vault.ErrNoTerminal},
	{"vault.ErrNotEncrypted", vault.ErrNotEncrypted},
	{"vault.ErrNotUnlocked", vault.ErrNotUnlocked},
	{"vault.ErrPassphraseRequired", vault.ErrPassphraseRequired},
	{"vault.ErrSettingsUntrusted", vault.ErrSettingsUntrusted},
	{"vault.ErrStartOverInterrupted", vault.ErrStartOverInterrupted},
	{"vault.ErrWrongPassphrase", vault.ErrWrongPassphrase},

	{"vaultproc.ErrBusy", vaultproc.ErrBusy},
	{"vaultproc.ErrHandover", vaultproc.ErrHandover},
	{"vaultproc.ErrHandoverBusy", vaultproc.ErrHandoverBusy},
	{"vaultproc.ErrLockedDuringCall", vaultproc.ErrLockedDuringCall},
	{"vaultproc.ErrLockedBeforeCall", vaultproc.ErrLockedBeforeCall},
	{"vaultproc.ErrNoLog", vaultproc.ErrNoLog},
	{"vaultproc.ErrNoNames", vaultproc.ErrNoNames},
	{"vaultproc.ErrNoRecipient", vaultproc.ErrNoRecipient},
	{"vaultproc.ErrNoTokens", vaultproc.ErrNoTokens},
	{"vaultproc.ErrNotRunning", vaultproc.ErrNotRunning},
	{"vaultproc.ErrNotStarted", vaultproc.ErrNotStarted},
	{"vaultproc.ErrOutcomeUnknown", vaultproc.ErrOutcomeUnknown},
	{"vaultproc.ErrProgramRefused", vaultproc.ErrProgramRefused},
	{"vaultproc.ErrRefused", vaultproc.ErrRefused},
	{"vaultproc.ErrReplaced", vaultproc.ErrReplaced},
	{"vaultproc.ErrRunning", vaultproc.ErrRunning},
	{"vaultproc.ErrUnproven", vaultproc.ErrUnproven},
	{"vaultproc.ErrUnreadable", vaultproc.ErrUnreadable},
	{"vaultproc.ErrUnsupported", vaultproc.ErrUnsupported},
	{"vaultproc.ErrUpdatedBeforeCall", vaultproc.ErrUpdatedBeforeCall},
	{"vaultproc.ErrUpdatedDuringCall", vaultproc.ErrUpdatedDuringCall},
	{"vaultproc.ErrVersion", vaultproc.ErrVersion},
}

func sentinelNamed(name string) error {
	for _, s := range sentinels {
		if s.name == name {
			return s.err
		}
	}
	return nil
}
