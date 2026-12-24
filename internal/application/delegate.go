package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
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
}

// delegatedCall is a tool call as a caller hands it to the vault process, which checks all of it again. It says
// what the caller asked for and never what its connection may do or where it leads.
type delegatedCall struct {
	ConfigPath string        `json:"config_path"`
	Projects   []string      `json:"projects,omitempty"`
	Request    InvokeRequest `json:"request"`
	// Values are the secrets only the caller has, and Proxy is what its environment names.
	Values secret.CallerValues `json:"values"`
	Proxy  httpproxy.Config    `json:"proxy"`
}

// maxProxy bounds the proxy addresses of a call, which the kept transports hold on to.
const maxProxy = 8 << 10

var (
	errForeignCall = errors.New("the vault process runs only calls that read no local file, through a connection " +
		"whose credential is in the vault")
	errUnreadableCall = &InvalidRequestError{Message: "the vault process could not read the tool call"}
)

// DelegateInvokes lets the vault process run every call whose credential it holds, from the configuration at the
// absolute configPath. The core still checks the call first, so a mistake in it is told at once, but what the
// vault process decides counts. All other calls stay in this process.
func (c *Core) DelegateInvokes(configPath string) { c.delegation.configPath = configPath }

// delegates reports whether the vault process runs the call. A wait stays here, since the vault process gives a
// call no more time than an invoke has.
func (c *Core) delegates(ctx context.Context, descriptor capability.Descriptor, resolved *config.Resolved,
	refs []string) bool {
	_, waits := capability.WaitFrom(ctx)
	return c.delegation.configPath != "" && !waits && descriptor.LocalFiles == "" &&
		c.secrets.RunsInVaultProcess(resolved, refs)
}

// dispatch runs a call that passed every check before its handler, in this process or in the vault process. refs
// are the forward credentials it names.
func (c *Core) dispatch(ctx context.Context, handler capability.Handler, descriptor capability.Descriptor,
	resolved *config.Resolved, request InvokeRequest, refs []string) (InvokeResponse, error) {
	c.delegation.told = false
	if c.delegates(ctx, descriptor, resolved, refs) {
		return c.delegate(ctx, descriptor, resolved, request, refs)
	}
	if c.delegation.serving {
		if descriptor.LocalFiles != "" || resolved.Secrets.Type != config.CredentialTypeVault {
			return InvokeResponse{}, errForeignCall
		}
		if err := c.secrets.TakeValues(resolved, refs, c.delegation.values); err != nil {
			return InvokeResponse{}, err
		}
	}
	value, err := c.callHandler(ctx, handler, resolved, request.Arguments)
	if err != nil {
		return InvokeResponse{}, mapLocalFileError(descriptor, err)
	}
	return c.respond(descriptor, resolved, request, value)
}

// delegate hands the call to the vault process in place of its handler and answers what the core there did.
func (c *Core) delegate(ctx context.Context, descriptor capability.Descriptor, resolved *config.Resolved,
	request InvokeRequest, refs []string) (InvokeResponse, error) {
	request.Version, request.Connection = descriptor.Version, resolved.Name
	call := delegatedCall{ConfigPath: c.delegation.configPath, Projects: c.projects, Request: request,
		Proxy: *httpproxy.FromEnvironment()}
	answer, err := c.callHandler(ctx, func(ctx context.Context, resolved *config.Resolved, secrets *secret.Resolver,
		_ *redact.Redactor, _ json.RawMessage) (any, error) {
		var err error
		if call.Values, err = callerValues(ctx, resolved, secrets, refs); err != nil {
			return nil, err
		}
		data, err := marshalAsIs(call)
		if err != nil {
			return nil, err
		}
		return secrets.InvokeInVaultProcess(ctx, resolved, data)
	}, resolved, request.Arguments)
	switch {
	case errors.Is(err, vaultproc.ErrOutcomeUnknown):
		return InvokeResponse{}, errUnreadableOutcome
	case err != nil:
		return InvokeResponse{}, err
	}
	outcome := DecodeOutcome(answer.([]byte))
	if len(outcome.Audit) > 0 {
		c.delegation.told = true
		if c.audit != nil {
			_, _ = c.audit.Write(outcome.Audit)
		}
	}
	if outcome.Err != nil {
		return InvokeResponse{}, outcome.Err
	}
	if outcome.Response.Result, err = c.redactAgain(outcome.Response.Result); err != nil {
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
func (c *Core) redactAgain(result json.RawMessage) (json.RawMessage, error) {
	if c.redactor == nil || c.redactor.Apply(string(result)) == string(result) {
		return result, nil
	}
	value, err := normalize(result)
	if err != nil {
		return nil, err
	}
	return EncodeJSON(redactValue(c.redactor, value))
}

// ServeInvoke runs, in the vault process, the call a caller handed over as data and returns its encoded outcome.
// open builds the core for the configuration the call names, or refuses it; redactor is the one of that core and
// replaces the secrets of the call in everything the outcome holds.
func ServeInvoke(ctx context.Context, data []byte, redactor *redact.Redactor,
	open func(configPath string) (*Core, error)) (encoded []byte) {
	var audit bytes.Buffer
	var descriptor capability.Descriptor
	defer func() {
		// The core ends its own panics; an error it returned may still panic when its text is read.
		if recover() != nil {
			encoded = Outcome{Err: NewPanicError(descriptor), Audit: audit.Bytes()}.Encode(redactor)
		}
	}()
	refuse := func(err error) []byte { return Outcome{Err: err}.Encode(redactor) }
	var call delegatedCall
	if !decodeStrict(data, &call) || call.Request.Operation == OperationRequest ||
		len(call.Proxy.HTTPProxy)+len(call.Proxy.HTTPSProxy) > maxProxy {
		return refuse(errUnreadableCall)
	}
	core, err := open(call.ConfigPath)
	if err != nil {
		return refuse(err)
	}
	descriptor, _, _ = core.registry.Lookup(call.Request.Operation)
	core.delegation = delegation{serving: true, values: call.Values}
	core.SetProjects(call.Projects)
	core.SetAudit(&audit)
	response, err := core.Invoke(provider.WithProxy(ctx, call.Proxy), call.Request)
	return Outcome{Response: response, Err: err, Audit: audit.Bytes()}.Encode(redactor)
}
