package application

import (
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

// testCall is a connection test as a window hands it to the vault process: which saved connection, and what only
// the window has. Where it leads and whether it is approved, the process finds itself.
type testCall struct {
	ConfigPath string              `json:"config_path"`
	Home       string              `json:"home,omitempty"` // see callerHome
	Connection string              `json:"connection"`
	Values     secret.CallerValues `json:"values"`
	Proxy      httpproxy.Config    `json:"proxy"`
	EnvRoots   bool                `json:"env_roots,omitempty"` // see delegatedCall
}

// testAnswer is what a registered tester returned: its class, the text of a provider.TestFailure, or any other
// error as Outcome carries one.
type testAnswer struct {
	Class   provider.Class  `json:"class,omitempty"`
	Failure *string         `json:"failure,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

// TestInVaultProcess tests the saved connection resolved describes, of the configuration at the absolute
// configPath, in the vault process and returns what Registry.TestConnection returned there.
func TestInVaultProcess(ctx context.Context, secrets *secret.Resolver, resolved *config.Resolved,
	configPath string) (provider.Class, error) {
	data, err := marshalAsIs(testCall{ConfigPath: configPath, Home: callerHome(), Connection: resolved.Name,
		Values: secret.CallerValues{Own: secrets.VariableValues(resolved)}, Proxy: *httpproxy.FromEnvironment(),
		EnvRoots: provider.EnvRootsSet()})
	if err != nil {
		return "", err
	}
	sent, err := secrets.TestInVaultProcess(ctx, resolved, data)
	if err != nil {
		return "", err
	}
	var answer testAnswer
	switch {
	case !decodeStrict(sent, &answer):
		return "", errUnreadableOutcome
	case answer.Failure != nil:
		return answer.Class, &provider.TestFailure{Class: answer.Class, Text: *answer.Failure}
	case answer.Error != nil:
		return answer.Class, DecodeOutcome(answer.Error).Err
	}
	return answer.Class, nil
}

// ServeTest runs, in the vault process, the connection test a window handed over. open reads the configuration the
// window names, with the home directory of the window, and returns the saved connection with a resolver of
// secret.ForCall, or refuses; redactor is that resolver's and replaces the secrets of the test in everything the
// answer holds.
func ServeTest(ctx context.Context, sent *vaultproc.Call, redactor *redact.Redactor,
	open func(configPath, home, connection string) (*capability.Registry, *config.Resolved, *secret.Resolver, error),
) (executed vaultproc.Executed) {
	answer := func(class provider.Class, err error) {
		out := testAnswer{Class: class}
		var failed *provider.TestFailure
		switch {
		case errors.As(err, &failed):
			text := redactor.Apply(failed.Text)
			out.Failure = &text
		case err != nil:
			out.Error = Outcome{Err: err}.Encode(redactor)
		}
		// The fields hold strings and JSON encoded above, so encoding cannot fail.
		executed.Outcome, _ = marshalAsIs(out)
	}
	defer func() {
		if recover() != nil {
			answer("", NewPanicError(capability.Descriptor{}))
		}
	}()
	var call testCall
	if !decodeStrict(sent.Request, &call) || !validHome(call.Home) || len(call.Proxy.HTTPProxy)+len(call.Proxy.HTTPSProxy) > maxProxy {
		answer("", errUnreadableCall)
		return executed
	}
	registry, resolved, secrets, err := open(call.ConfigPath, call.Home, call.Connection)
	if err == nil && resolved.Secrets.Type != config.CredentialTypeVault {
		err = errForeignCall
	}
	if err == nil {
		err = secrets.TakeValues(resolved, nil, call.Values)
	}
	if err == nil {
		secrets.ForConnection(ctx, resolved) // binds the call, whose secrets it takes then
		err = secrets.TakeSecrets(resolved)
	}
	if err == nil {
		err = secrets.RequireApproval(ctx, resolved)
	}
	if err != nil {
		answer("", err)
		return executed
	}
	ctx = provider.WithCallerEnvRoots(ctx, call.EnvRoots)
	answer(registry.TestConnection(provider.WithProxy(ctx, call.Proxy), resolved, secrets, redactor))
	return executed
}
