package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	kitcli "github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// codeFor maps an error to its provider-independent code. Agents branch on the code instead of parsing
// the message.
func codeFor(err error) output.Code {
	var deadline *deadlineError
	if errors.As(err, &deadline) {
		if deadline.interrupted {
			return output.CodeRuntime
		}
		// An invoke that reached its limit is a timeout, whatever surfaced when it did.
		return output.CodeTimeout
	}
	code := application.ErrorCode(err)
	var (
		projection  *output.ProjectionError
		unsupported *output.UnsupportedValueError
		usage       *UsageError
	)
	if code == output.CodeRuntime &&
		(errors.As(err, &projection) || errors.As(err, &unsupported) || errors.As(err, &usage)) {
		return output.CodeUsage
	}
	return code
}

// fallbackStep is the next step of a refusal whose message already says what to do; the kit's diagnostic
// always carries one.
const fallbackStep = "Check the message and try again."

// unsureStep takes the place of fallbackStep where a change may have been applied.
const unsureStep = "Check the message and the current state before you repeat the call."

// failureFor is the diagnostic of err on the command line, for the kit to write and to map to an exit code.
// It adds only what Connect owns: the code, the next step per route, and the detail. A value that cannot be
// shown and a bad field selection are handed on as they are, so the kit classifies them as usage problems.
func failureFor(err error, format output.Format, redactor *redact.Redactor) error {
	var (
		unsupported *output.UnsupportedValueError
		projection  *output.ProjectionError
		deadline    *deadlineError
	)
	if !errors.As(err, &deadline) && (errors.As(err, &unsupported) || errors.As(err, &projection)) {
		if unsupported != nil {
			return unsupported
		}
		return projection
	}
	step := nextStep(err, routeCLI)
	if step == "" {
		step = fallbackStep
		if deadline != nil && deadline.unsure {
			step = unsureStep
		}
	}
	failure := &kitcli.Failure{Code: codeFor(err), Message: err.Error(), NextStep: step, Cause: err}
	if agent := nextStep(err, routeAgent); agent != "" && agent != nextStep(err, routeCLI) {
		failure.AgentNextStep = agent
	}
	var usage *UsageError
	failure.Usage = errors.As(err, &usage)
	var syntax *syntaxError
	failure.Syntax = errors.As(err, &syntax)
	if original := application.ProviderOriginalOf(err); original != nil && format != output.FormatJSON {
		// The provider's answer is a block of its own, so a person never reads it as Qatlas' text; with
		// --output json the detail below carries it instead.
		failure.External = &kitcli.ExternalAnswer{Source: "provider", Original: *original}
		return failure
	}
	failure.Detail = errorDetailFor(err, redactor)
	return failure
}

// route is the way a diagnostic reaches its caller. A next step that is an action of a person reads the
// same on both routes; one that points to discovery names the commands of the CLI or the tools of MCP.
type route int

const (
	routeCLI route = iota
	routeMCP
	// routeAgent is the CLI run with --agent: a next step that only a person can take is addressed to the
	// agent the same way the MCP broker addresses it. Every other step reads as on routeCLI.
	routeAgent
)

// nextStep is what to do about a refusal err, or "" where the message of the error already says it. It never
// names a secret, a secret source, or a target, so it is safe on every route: at most the name of a provider
// or a tool the request asked about.
func nextStep(err error, r route) string {
	switch codeFor(err) {
	case output.CodeAdminRequired:
		if r == routeMCP {
			return "agents do not manage credentials or the vault; ask the user"
		}
		return "run the command in a terminal and enter the passphrase, or manage it in 'qconnect tui'"
	case output.CodeVaultLocked:
		// Where a vault process runs, 'vault unlock' keeps the vault open for every later call, the
		// broker's included; elsewhere it only opens it for itself.
		switch {
		case vaultProcessPlatform && r == routeMCP:
			return "agents cannot unlock the vault; ask the user to run 'qconnect vault unlock' in a terminal, " +
				"which keeps it unlocked for later calls (a vault set to stay unlocked needs it after a lock too), then try again"
		case vaultProcessPlatform:
			return "run 'qconnect vault unlock' in a terminal, which keeps it unlocked for later commands " +
				"(a vault set to stay unlocked needs it after a lock too), then try again"
		case r == routeMCP:
			return "agents cannot unlock the vault; ask the user to unlock it"
		}
		return "run 'qconnect vault unlock' in a terminal, or press ctrl+l in 'qconnect tui'"
	case output.CodeApprovalRequired:
		return approvalStep(err, r)
	case output.CodeAuth:
		// Some providers answer a credential that lacks access with auth as well, so the step does not
		// claim which of the two happened.
		return "check or renew the credential of this connection with " +
			"'qconnect credential set <credential> <role>' or in 'qconnect tui'"
	case application.CodeConsentRequired, application.CodeConsentExpired, application.CodeScopeMissing:
		// Giving consent manages the credential, so it is a person's step, never an agent's.
		if r == routeMCP || r == routeAgent {
			return "an agent cannot give the consent of a credential; ask the user"
		}
		return "give the consent of this connection's credential with 'qconnect credential consent <credential>', " +
			"which covers the scopes of its tools, then try again"
	case application.CodeImpersonationDenied, application.CodeServiceAccountUnknown:
		// Who may impersonate a service account, and which one a connection names, is a person's setup.
		if r == routeMCP || r == routeAgent {
			return "an agent cannot change the service account of a connection or who may impersonate it; ask the user"
		}
		if codeFor(err) == application.CodeServiceAccountUnknown {
			return "correct service_account of this connection to an existing service account in config.yaml, " +
				"then approve the connection"
		}
		return "grant the account that gave the consent the role on the service account that lets it create " +
			"access tokens, as the provider's setup page says, then try again"
	case application.CodeCredentialUnusable:
		if r == routeMCP || r == routeAgent {
			return "agents do not manage credentials; ask the user"
		}
		return "store either a client ID or a service account key for the credential, and remove the other with " +
			"'qconnect credential delete <credential> <role>' or in 'qconnect tui'"
	case application.CodeRequestBlocked:
		// The person decided; asking again would only press them.
		return "do not request these tools again; tell the user if the task cannot go on without them"
	case application.CodeUnsupportedCapability, application.CodeConnectionSelection, application.CodeUnknownOperation,
		output.CodeTLS:
		return stepOfCode(err, r)
	case application.CodeUnknownConnection:
		var (
			unknown             *capability.UnknownConnectionError
			provider, operation string
		)
		if errors.As(err, &unknown) {
			provider, operation = unknown.Provider, unknown.Operation
		}
		if r == routeMCP {
			if operation != "" {
				return "call describe with operation " + operation +
					" and without connection for the connections that can run it"
			}
			if provider != "" {
				return "call search with list connections and provider " + provider +
					" for the configured connections"
			}
			return "call search with list connections for the configured connections"
		}
		if provider != "" {
			return "list the configured connections with 'qconnect connections " + provider + "'"
		}
		return "list the configured connections with 'qconnect connections'"
	}
	return ""
}

// nextStepError adds the next step of its code to a diagnostic. Unwrap keeps the classification of the error
// it carries, so code, detail, exit code, and audit stay what they were.
type nextStepError struct {
	err  error
	step string
}

func (e *nextStepError) Error() string { return e.err.Error() + "; " + e.step }
func (e *nextStepError) Unwrap() error { return e.err }

// withNextStep returns err with the next step its code names on route. The CLI and the MCP broker both call
// it before anything of the error is shown, so a message and its detail carry the same text.
func withNextStep(err error, r route) error {
	step := nextStep(err, r)
	if step == "" {
		return err
	}
	return &nextStepError{err: err, step: step}
}

// errorDetail is the machine-readable form of a diagnostic whose code alone does not say how to go on. For
// connection-ambiguous and connection-selection it names every route a connection may choose,
// each with the description its owner maintains and an empty one where there is none, so a caller picks a
// route without parsing the message. connection-selection names none when no connection offers the tool.
// Names and descriptions are all it publishes of a route: never a service, credential, target, or
// secret source.
type errorDetail struct {
	Code        output.Code                 `json:"code"`
	Message     string                      `json:"message"`
	Operation   string                      `json:"operation"`
	Connections []application.ConnectionRef `json:"connections"`
}

// unsupportedDetail is the machine-readable form of unsupported-capability: the refused connection and the
// stable reason the configuration rule gave, the same value 'qconnect tools --all' publishes. The reason is
// empty when a provider refused the request for a reason of its own.
type unsupportedDetail struct {
	Code       output.Code    `json:"code"`
	Message    string         `json:"message"`
	Operation  string         `json:"operation"`
	Connection string         `json:"connection"`
	Reason     config.Refusal `json:"reason"`
}

// confirmationDetail is the machine-readable form of confirmation-required for a tool that phrases what the
// call would do. The summary is derived from the arguments, redacted, neutralized, and bounded by the core.
type confirmationDetail struct {
	Code      output.Code `json:"code"`
	Message   string      `json:"message"`
	Operation string      `json:"operation"`
	Summary   string      `json:"summary"`
}

// providerErrorDetail is the machine-readable form of a failure that carries the provider's own account:
// Qatlas' code and message first, then the provider's answer as its own untrusted section.
type providerErrorDetail struct {
	Code     output.Code                 `json:"code"`
	Message  string                      `json:"message"`
	Provider *application.ProviderDetail `json:"provider"`
}

// errorDetailFor returns the detail of err, or nil when its code and message already say everything. The
// CLI and the MCP broker both publish exactly this value, after the same redaction as the message.
func errorDetailFor(err error, redactor *redact.Redactor) any {
	var deadline *deadlineError
	if errors.As(err, &deadline) {
		return nil
	}
	if original := application.ProviderDetailOf(err, redactor); original != nil {
		return &providerErrorDetail{Code: codeFor(err), Message: redactor.Error(err), Provider: original}
	}
	var unsupported *capability.UnsupportedError
	if errors.As(err, &unsupported) && unsupported.Connection != "" {
		return &unsupportedDetail{
			Code: application.CodeUnsupportedCapability, Message: redactor.Error(err),
			Operation: redactor.Apply(unsupported.Capability), Connection: redactor.Apply(unsupported.Connection),
			Reason: unsupported.Reason,
		}
	}
	var confirmation *application.ConfirmationRequiredError
	if errors.As(err, &confirmation) && confirmation.Summary != "" {
		return &confirmationDetail{
			Code: output.CodeConfirmationRequired, Message: redactor.Error(err),
			Operation: redactor.Apply(confirmation.Operation), Summary: confirmation.Summary,
		}
	}
	var (
		ambiguous *application.ConnectionAmbiguousError
		selection *application.ConnectionSelectionError
		code      output.Code
		operation string
		refs      []application.ConnectionRef
	)
	switch {
	case errors.As(err, &ambiguous):
		code, operation, refs = application.CodeConnectionAmbiguous, ambiguous.Operation, ambiguous.Connections
	case errors.As(err, &selection):
		code, operation, refs = application.CodeConnectionSelection, selection.Operation, nil
	default:
		return nil
	}
	connections := make([]application.ConnectionRef, len(refs))
	for i, connection := range refs {
		connections[i] = application.ConnectionRef{
			Name: redactor.Apply(connection.Name), ID: connection.ID, Description: redactor.Apply(connection.Description),
		}
	}
	return &errorDetail{
		Code: code, Message: redactor.Error(err), Operation: redactor.Apply(operation), Connections: connections,
	}
}

// classifyUserError marks everything the user can fix in their configuration or invocation as a usage
// problem: a missing, malformed, or inconsistent configuration, an unselectable connection, a capability
// that is not offered, and an unknown projection field. Any other failure, for example an unreadable file,
// stays a runtime error.
func classifyUserError(err error) error {
	if err == nil {
		return nil
	}
	// A timeout is a runtime failure even where the secret it waited for is what surfaced.
	var deadline *deadlineError
	if errors.As(err, &deadline) {
		return err
	}
	var (
		notFound     *config.NotFoundError
		invalid      *config.InvalidError
		selection    *config.SelectionError
		unknownConn  *capability.UnknownConnectionError
		unsupported  *capability.UnsupportedError
		projection   *output.ProjectionError
		invalidReq   *application.InvalidRequestError
		unknownOp    *application.UnknownOperationError
		ambiguous    *application.ConnectionAmbiguousError
		appSelection *application.ConnectionSelectionError
		confirmation *application.ConfirmationRequiredError
		denied       *application.PolicyDeniedError
		secretRef    *application.SecretRefNotAllowedError
		blocked      *application.RequestBlockedError

		missingSecret   *secret.MissingSecretError
		permission      *secret.PermissionError
		vaultPermission *vault.PermissionError
		approval        *secret.ApprovalRequiredError
	)
	switch {
	case errors.As(err, &notFound), errors.As(err, &invalid), errors.As(err, &selection),
		errors.As(err, &unknownConn), errors.As(err, &unsupported), errors.As(err, &projection),
		errors.As(err, &missingSecret), errors.As(err, &permission), errors.As(err, &vaultPermission),
		errors.As(err, &approval),
		errors.As(err, &invalidReq), errors.As(err, &unknownOp), errors.As(err, &ambiguous),
		errors.As(err, &confirmation), errors.As(err, &appSelection), errors.As(err, &denied), errors.As(err, &secretRef),
		errors.As(err, &blocked):
		return &UsageError{err}
	}
	return err
}

// approvalStep is nextStep for approval-required. Approving hands a secret to a connection, so it is a
// person's decision, never an agent's.
func approvalStep(err error, r route) string {
	var refused *secret.ApprovalRequiredError
	ownOutside := errors.As(err, &refused) && refused.OwnOutside != ""
	agent := r == routeMCP || r == routeAgent
	switch {
	case ownOutside && agent:
		return "an agent cannot change this; ask the user to store the connection's own credential in the vault " +
			"in 'qconnect tui' and then approve the connection"
	case ownOutside:
		return "store the connection's own credential in the vault in 'qconnect tui', then approve the connection " +
			"there or with 'qconnect vault approve'"
	case agent:
		return "the change to this connection is not approved; an agent cannot approve it, ask the user"
	}
	return "approve the connection as it is configured now: save it in 'qconnect tui' or run " +
		"'qconnect vault approve'"
}

// blockLineEnds puts the margin of providerBlock after everything a reader may take for the end of a line, so
// no text of the provider starts a line of its own.
var blockLineEnds = strings.NewReplacer("\r\n", "\n  | ", "\n", "\n  | ", "\r", "\n  | ", "\v", "\n  | ",
	"\f", "\n  | ", "\x1c", "\n  | ", "\x1d", "\n  | ", "\x1e", "\n  | ", "\u0085", "\n  | ",
	"\u2028", "\n  | ", "\u2029", "\n  | ")

// providerBlock renders the provider's own account for text, set apart by its header and a margin. The text
// it shows is already redacted and bounded by the core.
func providerBlock(detail *application.ProviderDetail) string {
	var w strings.Builder
	header := "provider answer (untrusted, not written by qconnect)"
	if detail.Status != 0 {
		header += fmt.Sprintf(", HTTP %d", detail.Status)
	}
	if detail.Truncated {
		header += ", truncated"
	}
	fmt.Fprintln(&w, header+":")
	for _, e := range detail.Errors {
		var parts []string
		for _, part := range []string{e.Type, e.Code} {
			if part != "" {
				parts = append(parts, part)
			}
		}
		line := strings.Join(parts, " ")
		if e.Path != "" {
			line += " at " + e.Path
		}
		if e.Message != "" {
			if line != "" {
				line += ": "
			}
			line += e.Message
		}
		fmt.Fprintf(&w, "  | %s\n", blockLineEnds.Replace(line))
	}
	if detail.Documentation != "" {
		fmt.Fprintf(&w, "  | documentation: %s\n", blockLineEnds.Replace(detail.Documentation))
	}
	return w.String()
}

// adaptErrors makes every command of the tree return what the kit's Execute writes: the diagnostic of
// failureFor, or an Exit for a code the command chose itself. A Failure or Exit a command already returns,
// the confirmation gate's refusal for one, stays as it is. The audit event of a mutation that completed
// before the failure is kept for opts.Diagnosed, which writes it after the diagnostic.
func adaptErrors(root *cobra.Command, opts *Options) {
	for _, c := range append([]*cobra.Command{root}, allCommands(root)...) {
		if runE := c.RunE; runE != nil {
			c.RunE = func(cmd *cobra.Command, args []string) error {
				return adaptError(runE(cmd, args), opts)
			}
		}
	}
}

func allCommands(c *cobra.Command) []*cobra.Command {
	var all []*cobra.Command
	for _, sub := range c.Commands() {
		all = append(all, sub)
		all = append(all, allCommands(sub)...)
	}
	return all
}

func adaptError(err error, opts *Options) error {
	if err == nil {
		return nil
	}
	opts.audit = auditFrom(err)
	var (
		exit    *cobracli.Exit
		failure *kitcli.Failure
	)
	if errors.As(err, &exit) || errors.As(err, &failure) {
		return err
	}
	return failureFor(err, opts.Format, opts.Redactor)
}
