package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/localfile"
	"github.com/castrowithcee/qatlas-connect/internal/membudget"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vaultproc"
	"github.com/castrowithcee/qatlas-kit/redact"
	"golang.org/x/net/http/httpproxy"
)

// delegation is how a Core shares a tool call with the vault process.
type delegation struct {
	// configPath is set in a caller that lets the vault process run its calls; see DelegateInvokes.
	configPath string
	// serving is set in the vault process, for a call a caller handed over; see ServeInvoke.
	serving bool
	// values are the secrets that call brought.
	values secret.CallerValues
	// told is set once the outcome of the vault process brought the audit event of the call.
	told bool
	// reqBytes is the size of the arguments as the caller sent them.
	reqBytes int64
	// answer is what the vault process answered; its log entry is then not this process's to write.
	answer *vaultproc.Answer
}

// delegatedCall is a tool call as a caller hands it to the vault process, which checks all of it again. It says
// what the caller asked for and never what its connection may do or where it leads.
type delegatedCall struct {
	ConfigPath string        `json:"config_path"`
	Home       string        `json:"home,omitempty"` // see callerHome
	Projects   []string      `json:"projects,omitempty"`
	Request    InvokeRequest `json:"request"`
	// Values are the secrets only the caller has, and Proxy is what its environment names. EnvRoots says that it
	// names certificates, never which.
	Values   secret.CallerValues `json:"values"`
	Proxy    httpproxy.Config    `json:"proxy"`
	EnvRoots bool                `json:"env_roots,omitempty"`
	// Wait is set for a call of 'qconnect wait'.
	Wait   *capability.WaitOptions `json:"wait,omitempty"`
	Origin logOrigin               `json:"origin"`
}

const (
	// maxProxy bounds the proxy addresses of a call, which the kept transports hold on to.
	maxProxy = 8 << 10
	// maxHome is the longest path a system opens.
	maxHome = 32 << 10
)

// callerHome is what "~" stands for in the configuration in this process, which may have been told another home
// directory than the system knows and the vault process uses. It only decides which connections apply to a project and
// what a files entry may name. The vault process reads or writes nothing below it.
func callerHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if home, err = filepath.Abs(home); err != nil {
		return ""
	}
	return home
}

func validHome(home string) bool {
	return home == "" || filepath.IsAbs(home) && len(home) <= maxHome && !strings.ContainsRune(home, 0)
}

var (
	errForeignCall    = errors.New("the vault process runs only calls through a connection whose credential is in the vault")
	errUnreadableCall = &InvalidRequestError{Message: "the vault process could not read the tool call"}
)

// DelegateInvokes lets the vault process run every call whose credential it holds, from the configuration at the
// absolute configPath. The core still checks the call first, so a mistake in it is told at once, but what the
// vault process decides counts. All other calls stay in this process.
func (c *Core) DelegateInvokes(configPath string) { c.delegation.configPath = configPath }

// delegates reports whether the vault process runs the call.
func (c *Core) delegates(resolved *config.Resolved, refs []string) bool {
	return c.delegation.configPath != "" && c.secrets.RunsInVaultProcess(resolved, refs)
}

// dispatch runs a call that passed every check before its handler, in this process or in the vault process. refs
// are the forward credentials it names.
func (c *Core) dispatch(ctx context.Context, handler capability.Handler, descriptor capability.Descriptor,
	resolved *config.Resolved, request InvokeRequest, refs []string) (InvokeResponse, error) {
	c.delegation.told, c.delegation.answer = false, nil
	if c.delegates(resolved, refs) {
		response, err := c.delegate(ctx, descriptor, resolved, request, refs)
		if c.delegation.answer != nil || !secret.NotHeld(err) {
			return response, err
		}
		// The call did not run. Here it ends the same way once it needs a secret, and some calls need none.
	}
	if c.delegation.serving {
		if resolved.Secrets.Type != config.CredentialTypeVault {
			return InvokeResponse{}, errForeignCall
		}
		err := c.secrets.TakeValues(resolved, refs, c.delegation.values)
		if err == nil {
			err = c.secrets.TakeSecrets(resolved)
		}
		if err != nil {
			return InvokeResponse{}, err
		}
	}
	value, err := c.callHandler(ctx, handler, resolved, request.Arguments)
	err = c.endedByProcess(ctx, descriptor, resolved, err)
	if err != nil && ctx.Err() != context.Canceled && membudget.From(ctx).Expired() {
		err = withoutMemory(descriptor)
	}
	if err != nil {
		return InvokeResponse{}, mapLocalFileError(descriptor, err)
	}
	var response InvokeResponse
	membudget.Alone(ctx, func() { response, err = c.respond(descriptor, resolved, request, value) })
	return response, err
}

// endedByProcess is err, or in its place what a vault process means that ended the call itself.
func (c *Core) endedByProcess(ctx context.Context, descriptor capability.Descriptor, resolved *config.Resolved,
	err error) error {
	cause := context.Cause(ctx)
	switch {
	case err == nil, !c.delegation.serving:
	case descriptor.Risk.Effect == capability.EffectRead && endedByLock(cause, err):
		// A change that a lock cut off stays canceled, since it may have been applied.
		return secret.LockedFor(resolved)
	case errors.Is(cause, vaultproc.ErrUpdatedDuringCall):
		return vaultproc.ErrUpdatedDuringCall // whatever the handler made of the end of its context
	}
	return err
}

// withoutMemory is the error of a call that could not read an answer in time because others held the memory.
func withoutMemory(descriptor capability.Descriptor) error {
	message := "the answer could not be read in time, because other calls held the memory of the vault process"
	if descriptor.Risk.Effect != capability.EffectRead {
		message += "; the change may have been applied, read the current state before repeating it"
	}
	return &provider.Error{Class: provider.ClassTimeout, Op: descriptor.ID, Message: message}
}

// delegate hands the call to the vault process in place of its handler and answers what the core there did.
func (c *Core) delegate(ctx context.Context, descriptor capability.Descriptor, resolved *config.Resolved,
	request InvokeRequest, refs []string) (InvokeResponse, error) {
	request.Version, request.Connection = descriptor.Version, resolved.Name
	call := delegatedCall{ConfigPath: c.delegation.configPath, Home: callerHome(), Projects: c.projects, Request: request,
		Proxy: *httpproxy.FromEnvironment(), EnvRoots: provider.EnvRootsSet(), Origin: c.logOrigin()}
	wait, waits := capability.WaitFrom(ctx)
	if waits {
		call.Wait = &wait
	}
	values, err := c.callHandler(ctx, func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
		_ *redact.Redactor, _ json.RawMessage) (any, error) {
		return callerValues(ctx, resolved, secrets, refs)
	}, resolved, request.Arguments)
	if err != nil {
		return InvokeResponse{}, err
	}
	call.Values = values.(secret.CallerValues)
	data, err := marshalAsIs(call)
	if err != nil {
		return InvokeResponse{}, err
	}
	files := localfile.NewServer(ctx, resolved, descriptor.LocalFiles)
	// Not given up on after the grace of a handler: the vault process gives up on the handler, and the client on it.
	answer, err := c.secrets.InvokeInVaultProcess(ctx, resolved, vaultproc.Invocation{Request: data, Waits: waits,
		Files: files.Answer})
	files.Close()
	c.delegation.answer = answer
	if err != nil {
		if lost := writtenWithoutOutcome(ctx, files, descriptor); lost != nil {
			return InvokeResponse{}, lost
		}
	}
	_, err = c.canceled(ctx, handled{err: err})
	switch {
	case errors.Is(err, vaultproc.ErrLockedDuringCall) && descriptor.Risk.Effect == capability.EffectRead:
		return InvokeResponse{}, secret.LockedFor(resolved)
	case err != nil:
		return InvokeResponse{}, err
	}
	outcome := DecodeOutcome(answer.Outcome)
	if len(outcome.Audit) > 0 {
		c.delegation.told = true
		if c.audit != nil {
			_, _ = c.audit.Write(outcome.Audit)
		}
	}
	if outcome.Err != nil {
		return InvokeResponse{}, outcome.Err
	}
	if outcome.Response.Result, err = c.redactAgain(descriptor.OutputSchema, outcome.Response.Result); err != nil {
		return InvokeResponse{}, invalidProviderResponse(descriptor)
	}
	return outcome.Response, nil
}

// callerValues collects the secrets the vault process needs from this one for a call that names the forward
// credentials refs. Those of the system credential store are read under the rule a handler reads them by.
func callerValues(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
	refs []string) (secret.CallerValues, error) {
	values := secret.CallerValues{Own: secrets.VariableValues(resolved), Forwarded: map[string]map[string]string{}}
	for _, ref := range refs {
		if resolved.Forward[ref].Type != config.CredentialTypeKeyring {
			continue
		}
		fields, err := capability.ResolveSecretRef(ctx, resolved, secrets, ref)
		if err != nil {
			return secret.CallerValues{}, err
		}
		values.Forwarded[ref] = fields
	}
	return values, nil
}

// redactAgain replaces in a result of the vault process the secrets this process knows from its own calls. That
// process already replaced those of the call.
func (c *Core) redactAgain(schema, result json.RawMessage) (json.RawMessage, error) {
	if c.redactor == nil || c.redactor.Apply(string(result)) == string(result) {
		return result, nil
	}
	value, err := normalize(result)
	if err != nil {
		return nil, err
	}
	return EncodeJSON(redactResult(c.redactor, schema, value))
}

// ServeInvoke runs, in the vault process, the call a caller handed over. open builds the core for the configuration
// the call names, with the home directory of its caller, or refuses the call; wait is set for a call of 'qconnect
// wait'. redactor is the one of that core and replaces the secrets of the call in everything the outcome holds.
func ServeInvoke(ctx context.Context, sent *vaultproc.Call, redactor *redact.Redactor,
	open func(configPath, home, operation string, wait *capability.WaitOptions) (*Core, error)) (executed vaultproc.Executed) {
	start := time.Now()
	var audit bytes.Buffer
	var descriptor capability.Descriptor
	var call delegatedCall
	kept := &entryKeeper{}
	answer := func(response InvokeResponse, err error) {
		executed.Entry = kept.withOrigin(call, err)
		if kept.entry == nil {
			executed.Entry.Duration = time.Since(start)
		}
		membudget.Alone(ctx, func() {
			executed.Outcome = Outcome{Response: response, Err: err, Audit: audit.Bytes()}.Encode(redactor)
		})
	}
	defer func() {
		// The core ends its own panics; an error it returned may still panic when its text is read.
		if recover() != nil {
			answer(InvokeResponse{}, NewPanicError(descriptor))
		}
	}()
	if !decodeStrict(sent.Request, &call) || !validHome(call.Home) || call.Request.Operation == OperationRequest ||
		len(call.Proxy.HTTPProxy)+len(call.Proxy.HTTPSProxy) > maxProxy || (call.Wait != nil) != sent.Waits {
		answer(InvokeResponse{}, errUnreadableCall)
		return executed
	}
	clear(sent.Request)
	sent.Request = nil // call holds a copy of the arguments
	core, err := open(call.ConfigPath, call.Home, call.Request.Operation, call.Wait)
	if err != nil {
		answer(InvokeResponse{}, err)
		return executed
	}
	descriptor, _, _ = core.registry.Lookup(call.Request.Operation)
	core.delegation = delegation{serving: true, values: call.Values}
	core.SetProjects(call.Projects)
	core.SetAudit(&audit)
	core.SetInvokeLog(kept, "", nil)
	// No call opens a file in the vault process, where it could reach more than its caller may.
	ctx = localfile.WithOpener(ctx, localfile.Remote(sent.Files.Ask))
	if call.Wait != nil {
		ctx = capability.WithWait(ctx, *call.Wait)
	}
	ctx = provider.WithCallerEnvRoots(ctx, call.EnvRoots)
	response, err := core.Invoke(provider.WithProxy(ctx, call.Proxy), call.Request)
	executed.Ended = core.late.ended
	answer(response, err)
	return executed
}
