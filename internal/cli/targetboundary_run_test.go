package cli

// The runner of the target boundary test: it invokes a tool through the application core and the shipped
// handlers, while every request the provider would send ends in a transport of the test.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// boundaryRequest is one request a provider tried to send.
type boundaryRequest struct {
	method string
	// text is what the request says: its decoded address, the headers that carry an operation or an account,
	// and its body.
	text string
}

func (r boundaryRequest) String() string {
	return r.method + " " + strings.Join(strings.Fields(r.text), " ")
}

// boundaryRun is one invocation: the requests it tried to send and how it ended.
type boundaryRun struct {
	mu       sync.Mutex
	plan     *boundaryPlan
	requests []boundaryRequest
	// over ends the recording: a name lookup may go on after the call that asked for it.
	over bool
	err  error
	// number is the part of the secrets of this run that no other run has.
	number string
}

// sent is what the run sent, without its own number, so two runs that sent the same compare as equal.
func (r *boundaryRun) sent() string {
	var lines []string
	for _, request := range r.requests {
		lines = append(lines, strings.ReplaceAll(request.String(), r.number, ""))
	}
	return strings.Join(lines, "\n")
}

type boundaryRunKey struct{}

// boundaryDial is the method of an attempt to reach a server other than by HTTP.
const boundaryDial = "DIAL"

// boundaryNet takes the place of the network. A request belongs to the run its context carries.
type boundaryNet struct {
	stray atomic.Int32
}

// boundaryTokenHost answers the token grants of the providers that use access tokens.
const boundaryTokenHost = "oauth2.googleapis.com"

var errBoundaryOffline = errors.New("the target boundary test has no network")

// install replaces the transport every provider client ends in and the resolver every other connection
// needs, which is how the mail providers reach a server, until the test ends.
func (n *boundaryNet) install(t *testing.T) {
	t.Helper()
	transport, resolver := http.DefaultTransport, net.DefaultResolver
	http.DefaultTransport = n
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: n.dial}
	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = transport, resolver })
}

func (n *boundaryNet) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	run, ok := ctx.Value(boundaryRunKey{}).(*boundaryRun)
	if !ok {
		n.stray.Add(1)
		return nil, errBoundaryOffline
	}
	run.record(boundaryRequest{method: boundaryDial})
	return nil, errBoundaryOffline
}

func (n *boundaryNet) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	run, ok := req.Context().Value(boundaryRunKey{}).(*boundaryRun)
	if !ok {
		n.stray.Add(1)
		return nil, errBoundaryOffline
	}
	address, err := url.PathUnescape(req.URL.String())
	if err != nil {
		address = req.URL.String()
	}
	record := boundaryRequest{method: req.Method, text: strings.Join([]string{address,
		req.Header.Get("X-Amz-Target"), req.Header.Get("Destination"), string(body)}, " ")}
	status, answer := http.StatusOK, run.plan.grant
	// A token grant names no target, so it is not recorded.
	if req.URL.Host != boundaryTokenHost {
		run.record(record)
		status, answer = run.plan.provider.reply(record)
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1,
		ProtoMinor: 1, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(answer)), ContentLength: int64(len(answer)), Request: req}, nil
}

// record keeps a request of a run that is not over. One lookup dials several times, which counts once.
func (r *boundaryRun) record(request boundaryRequest) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.over && (request.method != boundaryDial || !slices.Contains(r.requests, request)) {
		r.requests = append(r.requests, request)
	}
}

func (r *boundaryRun) end(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.over, r.err = true, err
}

// boundaryPatience ends a run that waits for something, and is long enough for a slow machine.
const boundaryPatience = time.Minute

// boundaryHost is the server of a provider without a fixed one, by the number of the plan.
const boundaryHost = "plan%06d.example.com"

// boundaryRuns numbers the runs and boundarySerials the plans.
var boundaryRuns, boundarySerials atomic.Int64

// boundaryPlan is everything the runs of one tool in one case share.
type boundaryPlan struct {
	registry  *capability.Registry
	provider  *boundaryProvider
	metadata  config.ProviderMetadata
	tool      capability.Descriptor
	theCase   boundaryCase
	arguments json.RawMessage
	files     string
	// serial is the number of the plan and grant the answer to a token grant.
	serial int64
	grant  string
	// bound and control are the two runs; a case that only watches has no control run.
	bound, control *boundaryRun
}

// invoke runs the tool once through a connection bound to targets.
func (p *boundaryPlan) invoke(targets []string) *boundaryRun {
	// Names and secrets of its own keep a run off the request budget and the cached token of every other run.
	// The number is high, so it is part of no other value.
	number := strconv.FormatInt(700000+boundaryRuns.Add(1), 10)
	run := &boundaryRun{plan: p, number: number}
	values, secrets := map[string]string{}, map[string]string{}
	for _, role := range p.metadata.SecretRoles {
		value, ok := p.provider.secrets[role.Name]
		switch {
		case !ok && role.Optional:
			continue
		case !ok:
			value = "synthetic0value0for0boundary0tests0000000"
		}
		name := "BOUNDARY_" + strings.ToUpper(strings.ReplaceAll(role.Name, "-", "_"))
		if cut, ok := strings.CutSuffix(value, "000000"); ok {
			value = cut + number
		}
		values[role.Name], secrets[name] = name, value
	}
	service, credential, connection := "service"+number, "credential"+number, "connection"+number
	endpoint := config.Service{Provider: p.metadata.ID, Addresses: p.provider.addresses}
	if !p.metadata.NoBaseURL {
		endpoint.BaseURL = cmp.Or(p.provider.baseURL, p.metadata.DefaultBaseURL,
			"https://"+fmt.Sprintf(boundaryHost, p.serial))
	}
	cfg := &config.Config{Version: 4,
		Services: map[string]config.Service{service: endpoint},
		Credentials: map[string]config.Credential{
			credential:         {Type: config.CredentialTypeEnv, Values: values},
			conformanceForward: {Type: config.CredentialTypeKeyring, Forward: true, Fields: []string{"value"}},
		},
		Connections: map[string]config.Connection{connection: {Service: service, Credential: credential,
			Targets: targets, Tools: []string{p.tool.ID}, ForwardSecrets: []string{conformanceForward},
			Files: config.Files{Read: []string{p.files}, Write: []string{p.files}}}},
	}
	if p.metadata.NoBaseURL {
		// Only a configuration that knows the providers reads the addresses of a service.
		known := config.New(p.registry)
		known.Services, known.Credentials, known.Connections = cfg.Services, cfg.Credentials, cfg.Connections
		cfg = known
	}
	store := secret.NewMemoryStore()
	_ = store.Set(secret.StoreKey(conformanceForward, "value"), "synthetic-forward-value")
	redactor := &redact.Redactor{}
	resolver := secret.NewWith(func(name string) string { return secrets[name] }, store, nil, redactor)
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), boundaryRunKey{}, run), boundaryPatience)
	defer cancel()
	_, err := application.New(p.registry, cfg, resolver, redactor).Invoke(ctx, application.InvokeRequest{
		Operation: p.tool.ID, Version: p.tool.Version, Connection: connection, Arguments: p.arguments, Confirmed: true})
	run.end(err)
	return run
}

// boundaryFiles writes a file for every local path among the arguments and puts the path of that file in its
// place.
func boundaryFiles(t *testing.T, arguments map[string]any, dir string) {
	t.Helper()
	walkStrings(arguments, func(name, value string) string {
		if !strings.HasPrefix(value, "~/") && name != "local_path" {
			return value
		}
		path := filepath.Join(dir, filepath.Base(value))
		if _, err := os.Stat(path); err == nil {
			return path // A run of another tool may be reading it.
		}
		if err := os.WriteFile(path, []byte(boundaryPicture), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	})
}

// boundaryPicture starts like a PNG file, since some tools look at the content of what they upload.
const boundaryPicture = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00"

// walkStrings replaces every string in arguments by what change makes of it and of the member it sits in.
func walkStrings(arguments map[string]any, change func(name, value string) string) {
	walkNamed("", arguments, change)
}

func walkNamed(name string, value any, change func(name, value string) string) any {
	switch value := value.(type) {
	case string:
		return change(name, value)
	case map[string]any:
		for key, member := range value {
			value[key] = walkNamed(key, member, change)
		}
	case []any:
		for i, member := range value {
			value[i] = walkNamed(name, member, change)
		}
	}
	return value
}
