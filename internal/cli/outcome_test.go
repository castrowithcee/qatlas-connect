package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

const outcomeSecret = `canary"<9f3a>\value`

// failuresOfCore are the failures of a call before its handler runs. Like the failures below they hold the
// registered secret wherever a text can.
func failuresOfCore() map[string]error {
	const operation, name = "github.issues.list", "wiki " + outcomeSecret
	refs := []application.ConnectionRef{
		{Name: name, ID: "k3x9", Description: "main " + outcomeSecret + strings.Repeat(" long", 30)}, {Name: "other"},
	}
	return map[string]error{
		"config not found":        &config.NotFoundError{Path: "/c.yaml"},
		"config invalid":          &config.InvalidError{Path: "/c.yaml", Err: errors.New("version " + outcomeSecret)},
		"selection by domain":     &config.SelectionError{Domain: "wiki"},
		"selection by name":       &config.SelectionError{Domain: "wiki", Name: name},
		"unknown connection":      &capability.UnknownConnectionError{Name: name, Suggestion: "wiki", Provider: "github", Operation: operation, MayBeBound: true},
		"unsupported":             &capability.UnsupportedError{Capability: operation},
		"unsupported with reason": &capability.UnsupportedError{Connection: name, Capability: operation, Reason: config.RefusalToolsList, Advice: capability.Advice{Request: "wiki"}},
		"switched off":            &capability.UnsupportedError{Connection: name, Capability: operation, Reason: config.RefusalDisabled, Advice: capability.Advice{Enable: "wiki", Expired: true}},
		"invalid request":         &application.InvalidRequestError{Message: "$.x " + outcomeSecret},
		"unknown operation":       &application.UnknownOperationError{Operation: operation, Suggestion: "github.issues.get"},
		"renamed operation":       &application.UnknownOperationError{Operation: operation, RenamedTo: "github.issues.get"},
		"ambiguous":               &application.ConnectionAmbiguousError{Operation: operation, Connections: refs},
		"ambiguous selector":      &application.ConnectionAmbiguousError{Selector: name, Connections: refs},
		"no connection":           &application.ConnectionSelectionError{Operation: operation, Advice: capability.Advice{Correct: "wiki"}},
		"confirmation":            &application.ConfirmationRequiredError{Operation: operation, Summary: "deletes 3 pages"},
		"overwrite":               &application.ConfirmationRequiredError{Operation: operation, Overwrite: true},
		"secret reference":        &application.SecretRefNotAllowedError{Operation: operation, Argument: "key", Reference: name},
		"request blocked":         &accessrequest.BlockedError{Connection: name, Tools: []string{operation}},
		"policy":                  &application.PolicyDeniedError{Operation: operation},
		"invalid response":        &application.InvalidProviderResponseError{Operation: operation, Reason: "is short", MayHaveChanged: true},
		"admin":                   &application.AdminRequiredError{},
		"admin with reason":       &application.AdminRequiredError{Reason: "no terminal"},
	}
}

// failuresOfHandlers are the failures of the secrets, the vault, the local files, and the call as a whole.
func failuresOfHandlers() map[string]error {
	const name = "wiki " + outcomeSecret
	missing := &secret.MissingSecretError{Credential: name, Role: "token", Type: config.CredentialTypeKeyring,
		Checked: []string{"QCONNECT_WIKI_TOKEN", "the system keyring (locked)"}, Err: secret.ErrLocked}
	return map[string]error{
		"file permission":        &secret.PermissionError{Path: "/x", Mode: 0o644},
		"vault permission":       &vault.PermissionError{Path: "/x", Mode: 0o644},
		"missing secret":         missing,
		"missing forward secret": &secret.MissingSecretError{Credential: "c", Role: "r", Type: config.CredentialTypeVault, Forward: true},
		"unmigrated secret":      &secret.MissingSecretError{Credential: "c", Role: "r", Type: config.CredentialTypeVault, Unmigrated: true},
		"vault locked":           &secret.VaultLockedError{Credential: name, Role: "token"},
		"vault without phrase":   &secret.VaultLockedError{NoPassphrase: true},
		"no passphrase":          fmt.Errorf("read: %w", vault.ErrNoPassphrase),
		"approval":               &secret.ApprovalRequiredError{Connection: name, Credential: "c", Missing: true},
		"approval of forward":    &secret.ApprovalRequiredError{Connection: name, Credential: "c", OwnOutside: "own"},
		"vault process": &secret.VaultProcessError{Credential: name, Role: "token",
			Err: &vaultproc.PeerError{PID: 7, Err: vaultproc.ErrVersion}},
		"local path":  &localfile.PathError{Argument: "local_path", Direction: config.LocalFilesRead, Reason: "must not be empty"},
		"range":       &localfile.RangeError{Reason: "is empty"},
		"integrity":   &localfile.IntegrityError{Reason: "is short"},
		"projection":  &output.ProjectionError{Field: name, Available: []string{"a", "b"}},
		"value":       &output.UnsupportedValueError{Format: output.FormatTable, Field: "a", Type: "map"},
		"canceled":    context.Canceled,
		"deadline":    context.DeadlineExceeded,
		"unknown":     errors.New("encode: " + outcomeSecret + " \xff\xfe"),
		"wrapped":     fmt.Errorf("a: %w", fmt.Errorf("b %s: %w", outcomeSecret, missing)),
		"joined":      errors.Join(errors.New("first"), &provider.Error{Class: provider.ClassAuth, Op: "list", Message: "x"}, missing),
		"two answers": fmt.Errorf("%w; %w", &application.InvalidRequestError{Message: "x"}, missing),
	}
}

func failuresOfProviders() map[string]error {
	failures := map[string]error{}
	for _, class := range []provider.Class{provider.ClassUnreachable, provider.ClassTLS, provider.ClassAuth,
		provider.ClassPermission, provider.ClassNotFound, provider.ClassTimeout, provider.ClassRateLimited,
		provider.ClassInvalidResponse, provider.ClassProviderError, provider.ClassConsentRequired,
		provider.ClassConsentExpired, provider.ClassScopeMissing, provider.ClassCredentialUnusable,
		provider.ClassImpersonationDenied, provider.ClassServiceAccountUnknown} {
		failures["provider "+string(class)] = &provider.Error{Class: class, Op: "list", Message: "refused " + outcomeSecret,
			Cause: provider.CauseDNS, Original: &provider.Original{Status: 422, Documentation: "https://docs.invalid/" + outcomeSecret,
				Entries: []provider.OriginalEntry{
					{Type: "t", Code: "c", Path: "$.p", Message: strings.Repeat("é", 390) + outcomeSecret + " \xe9\xe8 tail\nqconnect: x"},
					{Message: outcomeSecret},
				}}}
	}
	return failures
}

// printedFailure is everything the CLI writes for a failed invoke and its exit code.
func printedFailure(sig, ctx context.Context, err error, audit []byte, redactor *redact.Redactor, args ...string) string {
	var stdout, stderr bytes.Buffer
	opts := &Options{Redactor: redactor}
	cmd := newRootCommand(opts, sharedRegistry())
	cmd.RunE = func(*cobra.Command, []string) error {
		return opts.failedCall(sig, ctx, time.Minute, err, sharedRegistry(), "github.issues.create", audit)
	}
	code := run(cmd, opts, args, &stdout, &stderr)
	return fmt.Sprintf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
}

func TestCarriedFailureIsPrintedTheSame(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("QCONNECT_HOME", "")
	t.Setenv("QCONNECT_CONFIG", "")
	redactor := &redact.Redactor{}
	redactor.Add(outcomeSecret)
	failures := failuresOfCore()
	maps.Copy(failures, failuresOfHandlers())
	maps.Copy(failures, failuresOfProviders())
	running := context.Background()
	stopped, stop := context.WithCancel(running)
	stop()
	late, end := context.WithDeadline(running, time.Unix(1, 0))
	defer end()
	audit := []byte(`{"request_id":"1","operation":"x","result":"y"}` + "\nqconnect: warning: " + outcomeSecret + "\n")

	for name, before := range failures {
		t.Run(name, func(t *testing.T) {
			form := application.Outcome{Err: before, Audit: audit}.Encode(redactor)
			if bytes.Contains(form, []byte("9f3a")) {
				t.Errorf("the form holds the secret: %s", form)
			}
			after := application.DecodeOutcome(form)
			for ending, ctx := range map[string][2]context.Context{
				"by itself": {running, running}, "interrupted": {stopped, stopped}, "at the limit": {running, late},
			} {
				for _, args := range [][]string{nil, {"--agent"}, {"--output", "json"}} {
					want := printedFailure(ctx[0], ctx[1], before, audit, redactor, args...)
					if got := printedFailure(ctx[0], ctx[1], after.Err, after.Audit, redactor, args...); got != want {
						t.Errorf("CLI %v, ended %s:\n%s\nwant:\n%s", args, ending, got, want)
					}
				}
				answer := func(err error) string {
					err = endedCall(ctx[0], ctx[1], time.Minute, err, sharedRegistry(), "github.issues.create")
					encoded, encodeErr := json.Marshal(toolResult(nil, err, redactor))
					if encodeErr != nil {
						t.Fatal(encodeErr)
					}
					return string(encoded)
				}
				if got, want := answer(after.Err), answer(before); got != want {
					t.Errorf("MCP, ended %s:\n%s\nwant:\n%s", ending, got, want)
				}
			}
		})
	}
}

func TestCarriedResultIsPrintedTheSame(t *testing.T) {
	before := application.InvokeResponse{Operation: "github.issues.get", Version: 2, Connection: "wiki",
		Result: json.RawMessage(`{"body":"\u003cb\u003e é \u2028","id":12345678901234567890}`)}
	outcome := application.DecodeOutcome(application.Outcome{Response: before}.Encode(&redact.Redactor{}))
	if outcome.Err != nil || outcome.Audit != nil {
		t.Fatalf("outcome = %+v", outcome)
	}
	printed := func(response application.InvokeResponse) string {
		var stdout bytes.Buffer
		if err := writeEnvelope(&stdout, response); err != nil {
			t.Fatal(err)
		}
		answer, err := json.Marshal(toolResult(response, nil, &redact.Redactor{}))
		if err != nil {
			t.Fatal(err)
		}
		return stdout.String() + string(answer)
	}
	if got, want := printed(outcome.Response), printed(before); got != want {
		t.Errorf("printed %s, want %s", got, want)
	}
}
