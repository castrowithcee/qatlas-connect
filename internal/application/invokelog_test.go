package application

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// TestInvokeWritesTheInvocationLog covers the invocation log's part that lives in Core.Invoke: every call
// appends one entry, whatever it returns, without ever writing the arguments it was called with, and a log
// failure never changes the invoke's own result.
func TestInvokeWritesTheInvocationLog(t *testing.T) {
	dir := t.TempDir()
	logger := invokelog.New(dir, 90)

	// withValue=false leaves the credential's env var unset, so the mutation below fails with missing-secret
	// before it reaches the provider: the log still gets an entry for it, unverified like any other, with the
	// connection and the effect the descriptor names, exactly as it would for a vault-locked or an
	// unencrypted-vault failure, none of which needs its own case here since Invoke never sees the difference.
	core, _ := testCore(t, []string{"primary"}, nil, false)
	core.SetInvokeLog(logger, "cli", nil)

	const canary = "canary-argument-value-must-not-be-logged"
	_, err := core.Invoke(context.Background(), InvokeRequest{
		Operation: "fake.pages.get", Connection: "primary", Arguments: json.RawMessage(`{"id":"` + canary + `"}`),
	})
	if err == nil {
		t.Fatal("Invoke() without the secret succeeded, want missing-secret")
	}

	report, err := invokelog.VerifyWith(dir, nil)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if report.Broken {
		t.Fatalf("Verify() report = %+v, want an intact chain", report)
	}
	if len(report.Days) != 1 || report.Days[0].Entries != 1 || report.Days[0].Unverified != 1 {
		t.Fatalf("report.Days = %+v, want one unverified entry", report.Days)
	}

	files, err := os.ReadDir(filepath.Join(dir, "logs"))
	if err != nil || len(files) != 2 { // the day file and the lock file
		t.Fatalf("logs dir entries = %v, %v", files, err)
	}
	var dayFile string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".jsonl") {
			dayFile = f.Name()
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "logs", dayFile))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if strings.Contains(string(data), canary) {
		t.Fatalf("invocation log contains the argument canary: %s", data)
	}
	if strings.Contains(string(data), `{"id"`) {
		t.Fatalf("invocation log contains argument bytes: %s", data)
	}
	var entry struct {
		invokelog.Entry
		MAC string `json:"mac"`
	}
	if err := json.Unmarshal(data[:len(data)-1], &entry); err != nil {
		t.Fatalf("Unmarshal(%s) error = %v", data, err)
	}
	if entry.Path != "cli" || entry.Operation != "fake.pages.get" || entry.Connection != "primary" ||
		entry.Effect != "read" || entry.Result != "missing-secret" || entry.MAC != "" {
		t.Fatalf("entry = %+v", entry)
	}
}

// TestInvokeLogFailureDoesNotChangeTheOutcome is the counterpart: a log that cannot be written must not
// touch the invoke's own result, error, or exit code, only warn on the audit writer.
func TestInvokeLogFailureDoesNotChangeTheOutcome(t *testing.T) {
	dir := t.TempDir()
	// A plain file where "logs" should be a directory makes every Append fail without touching anything
	// real, such as filesystem permissions the test runner may not control.
	if err := os.WriteFile(filepath.Join(dir, "logs"), []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	logger := invokelog.New(dir, 90)

	core, calls := testCore(t, []string{"primary"}, nil, true)
	core.SetInvokeLog(logger, "cli", nil)
	var audit strings.Builder
	core.SetAudit(&audit)

	response, err := core.Invoke(context.Background(), InvokeRequest{
		Operation: "fake.pages.get", Connection: "primary", Arguments: json.RawMessage(`{"id":"7"}`),
	})
	if err != nil {
		t.Fatalf("Invoke() error = %v, want the log failure to stay invisible to the caller", err)
	}
	var result map[string]any
	if err := json.Unmarshal(response.Result, &result); err != nil || result["ok"] != true {
		t.Fatalf("result = %s (%v)", response.Result, err)
	}
	if *calls != 1 {
		t.Fatalf("provider calls = %d, want 1", *calls)
	}
	if !strings.Contains(audit.String(), "could not write the invocation log") {
		t.Fatalf("audit = %q, want a warning about the invocation log", audit.String())
	}
}

func TestInvokeLogWarningSaysWhetherTheEntryWasWritten(t *testing.T) {
	cause := errors.New("cause")
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{cause, "could not write the invocation log: cause"},
		{&invokelog.UnsignedError{Err: cause}, "was written without a check value: cause"},
		{&invokelog.RetentionError{Err: cause}, "was written, but expired log files could not be removed: cause"},
	} {
		if got := InvokeLogWarning(tc.err); !strings.HasSuffix(got, tc.want) || (got == "") != (tc.want == "") {
			t.Errorf("InvokeLogWarning(%v) = %q, want it to end with %q", tc.err, got, tc.want)
		}
	}
}

// TestInvokeLogsMCPClientInfo confirms the MCP client's name and version, once installed with
// SetInvokeLog, reach the entry.
func TestInvokeLogsMCPClientInfo(t *testing.T) {
	dir := t.TempDir()
	logger := invokelog.New(dir, 90)
	core, _ := testCore(t, []string{"primary"}, nil, true)
	client := &invokelog.ClientInfo{Name: "test-client", Version: "1.2.3"}
	core.SetInvokeLog(logger, "mcp", client)

	if _, err := core.Invoke(context.Background(), InvokeRequest{
		Operation: "fake.pages.get", Connection: "primary", Arguments: json.RawMessage(`{"id":"7"}`),
	}); err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}

	data, err := os.ReadFile(latestDayFile(t, dir))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	var entry invokelog.Entry
	if err := json.Unmarshal(data[:len(data)-1], &entry); err != nil {
		t.Fatalf("Unmarshal(%s) error = %v", data, err)
	}
	if entry.Path != "mcp" || entry.Client == nil || *entry.Client != *client {
		t.Fatalf("entry = %+v, want path mcp and client %+v", entry, client)
	}
}

func latestDayFile(t *testing.T, vaultDir string) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(vaultDir, "logs"))
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".jsonl") {
			return filepath.Join(vaultDir, "logs", e.Name())
		}
	}
	t.Fatal("no day file found")
	return ""
}

// Provider text in a result or an error never reaches the invocation log: the entry holds only the
// operation, connection, effect, result code and duration, whether the call succeeds, fails in the
// provider, or returns a result the output schema refuses.
func TestInvokeLogNeverHoldsProviderResultOrErrorText(t *testing.T) {
	const canary = "canary-trigger-content-must-not-be-logged"
	answers := map[string]capability.Handler{
		"fake.pages.get": func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
			return map[string]any{"ok": true, "trigger": canary}, nil
		},
		"fake.pages.list": func(context.Context, *config.Resolved, *secret.Resolver, *redact.Redactor, json.RawMessage) (any, error) {
			return nil, errors.New(canary)
		},
	}
	registry := capability.NewRegistry()
	for id, handler := range answers {
		if err := registry.Register("fake", capability.Operation{
			Descriptor: testDescriptor(id, capability.EffectRead, capability.ConfirmationNone), Handler: handler}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.New()
	cfg.Services["s"] = config.Service{Provider: "fake", BaseURL: "https://example.invalid"}
	cfg.Credentials["c"] = config.Credential{Type: config.CredentialTypeEnv, Values: map[string]string{"token": "FAKE_TOKEN"}}
	cfg.Connections["primary"] = config.Connection{Service: "s", Credential: "c",
		Effects: []config.Effect{config.EffectRead}}
	redactor := &redact.Redactor{}
	dir := t.TempDir()
	core := New(registry, cfg, secret.NewWith(func(string) string { return "test-token" }, nil, nil, redactor), redactor)
	core.SetInvokeLog(invokelog.New(dir, 90), "cli", nil)

	for id := range answers {
		_, err := core.Invoke(context.Background(), InvokeRequest{
			Operation: id, Connection: "primary", Arguments: json.RawMessage(`{"id":"1"}`)})
		if err == nil {
			t.Fatalf("%s succeeded, want a failure", id)
		}
	}
	data, err := os.ReadFile(latestDayFile(t, dir))
	if err != nil || strings.Count(string(data), "\n") != 2 {
		t.Fatalf("log = %q, %v, want two entries", data, err)
	}
	if strings.Contains(string(data), canary) {
		t.Fatalf("invocation log contains provider text: %s", data)
	}
}

// TestInvokeLogsSizeCounters checks the exact byte counts of arguments and result, and that a failed call
// and an empty argument object are told apart from a missing counter.
func TestInvokeLogsSizeCounters(t *testing.T) {
	dir := t.TempDir()
	core, _ := testCore(t, []string{"primary"}, nil, true)
	core.SetInvokeLog(invokelog.New(dir, 90), "cli", nil)
	ctx := context.Background()

	args := json.RawMessage(`{"id":"7"}`)
	response, err := core.Invoke(ctx, InvokeRequest{Operation: "fake.pages.get", Connection: "primary", Arguments: args})
	if err != nil {
		t.Fatalf("Invoke() error = %v", err)
	}
	if _, err := core.Invoke(ctx, InvokeRequest{Operation: "fake.nope", Arguments: args}); err == nil {
		t.Fatal("Invoke(unknown operation) succeeded")
	}
	_, _ = core.Invoke(ctx, InvokeRequest{Operation: "fake.pages.get", Connection: "primary"})

	data, err := os.ReadFile(latestDayFile(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	var entries []invokelog.Entry
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		var e invokelog.Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}
	if e := entries[0]; e.ReqBytes == nil || *e.ReqBytes != int64(len(args)) ||
		e.RespBytes == nil || *e.RespBytes != int64(len(response.Result)) {
		t.Fatalf("success entry = %+v, want req_bytes %d and resp_bytes %d", e, len(args), len(response.Result))
	}
	if e := entries[1]; e.Result != "unknown-operation" || e.ReqBytes == nil || *e.ReqBytes != int64(len(args)) || e.RespBytes != nil {
		t.Fatalf("failure entry = %+v, want req_bytes only", e)
	}
	if e := entries[2]; e.ReqBytes == nil || *e.ReqBytes != 0 {
		t.Fatalf("empty-argument entry = %+v, want a recorded req_bytes of 0", e)
	}
}

// The entry of an invoke carries the connection's config id, and none where the connection has no id.
func TestInvokeLogCarriesTheConnectionID(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	for name, want := range map[string]string{"with id": id, "without id": ""} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			core, _ := testCore(t, []string{"primary"}, nil, true)
			connection := core.config.Connections["primary"]
			connection.ID = want
			core.config.Connections["primary"] = connection
			core.SetInvokeLog(invokelog.New(dir, 90), "cli", nil)

			if _, err := core.Invoke(context.Background(), InvokeRequest{
				Operation: "fake.pages.get", Connection: "primary", Arguments: json.RawMessage(`{"id":"7"}`),
			}); err != nil {
				t.Fatal(err)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "logs", "*.jsonl"))
			if len(files) != 1 {
				t.Fatalf("day files = %v", files)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			var entry invokelog.Entry
			if err := json.Unmarshal(data, &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Connection != "primary" || entry.ConnectionID != want ||
				strings.Contains(string(data), "connection_id") != (want != "") {
				t.Fatalf("entry = %s, want connection_id %q", data, want)
			}
		})
	}
}

// checkedLog appends like the vault process: it refuses an entry that does not validate, then signs it.
type checkedLog struct{ connlog.SigningWriter }

func (l checkedLog) Append(f invokelog.Fields) error {
	if err := f.Validate(); err != nil {
		return err
	}
	return l.SigningWriter.Append(f)
}

func unlockedVault(t *testing.T) *vault.Vault {
	t.Helper()
	vault.LowerWorkFactorForTests()
	store := vault.New(t.TempDir())
	if err := store.Set("gh", "token", "synthetic", func(string) (string, error) { return "log-phrase", nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Unlock("log-phrase"); err != nil {
		t.Fatal(err)
	}
	return store
}

// signedEntry is a line of the log with its check value.
type signedEntry struct {
	invokelog.Entry
	MAC string `json:"mac"`
}

func signedEntries(t *testing.T, vaultDir string) []signedEntry {
	t.Helper()
	data, err := os.ReadFile(latestDayFile(t, vaultDir))
	if err != nil {
		t.Fatal(err)
	}
	var entries []signedEntry
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		var entry signedEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	return entries
}

// What a caller wrote for a tool or a connection that does not exist reaches the log only in the form of a
// name, and never as the name of a management operation. Every call keeps its signed entry.
func TestInvokeLogTakesOnlyNamesOfWhatWasNotFound(t *testing.T) {
	store := unlockedVault(t)
	core, _ := testCore(t, []string{"primary"}, nil, true)
	var audit strings.Builder
	core.SetAudit(&audit)
	core.SetInvokeLog(checkedLog{connlog.SigningWriter{Logger: invokelog.New(store.Dir(), 0), Vault: store}}, "cli", nil)

	long := strings.Repeat("x", 300)
	const unknownTool, unknownConnection = "unknown-operation", "unknown-connection"
	tests := []struct {
		request InvokeRequest
		want    invokelog.Entry
	}{
		{InvokeRequest{Operation: "fake.pages." + long}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "free text of an agent"}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "vault.approve", Version: 3}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "config.connection.create"}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "config.target.list"}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "mcp/initialize"}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "fake.pages.*"}, invokelog.Entry{Result: unknownTool}},
		{InvokeRequest{Operation: "fake.pages.gte", Version: 2, Connection: "primary"},
			invokelog.Entry{Operation: "fake.pages.gte", Version: 2, Connection: "primary", Result: unknownTool}},
		{InvokeRequest{Operation: "fake.pages.gte", Version: -1, Connection: "some free text"},
			invokelog.Entry{Operation: "fake.pages.gte", Result: unknownTool}},
		{InvokeRequest{Operation: "fake.pages.get", Connection: long, Arguments: json.RawMessage(`{"id":"7"}`)},
			invokelog.Entry{Operation: "fake.pages.get", Version: 1, Effect: "read", Result: unknownConnection}},
		{InvokeRequest{Operation: "fake.pages.get", Connection: "primray|free text", Arguments: json.RawMessage(`{"id":"7"}`)},
			invokelog.Entry{Operation: "fake.pages.get", Version: 1, Effect: "read", Connection: "primray", Result: unknownConnection}},
	}
	for _, tt := range tests {
		if _, err := core.Invoke(context.Background(), tt.request); err == nil {
			t.Fatalf("Invoke(%+v) succeeded", tt.request)
		}
	}
	if audit.Len() != 0 {
		t.Fatalf("warnings = %s", audit.String())
	}

	entries := signedEntries(t, store.Dir())
	if len(entries) != len(tests) {
		t.Fatalf("log holds %d entries, want %d", len(entries), len(tests))
	}
	for i, got := range entries {
		want := tests[i].want
		if got.Operation != want.Operation || got.Version != want.Version || got.Connection != want.Connection ||
			got.Effect != want.Effect || got.Result != want.Result || got.MAC == "" {
			t.Errorf("entry of %.60q = %+v, want %+v, signed", tests[i].request.Operation, got, want)
		}
	}
}
