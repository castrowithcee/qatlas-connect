package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-connect/internal/provider/googlemeasurementprotocol"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// The invocation log never carries the personal values of an event request. No call gets as far as the
// network: the secret is missing, the confirmation is missing, or a value is refused.
func TestInvokeLogOmitsMeasurementProtocolPersonalValues(t *testing.T) {
	const tool = googlemeasurementprotocol.Provider + ".events.send"
	reg := capability.NewRegistry()
	if err := googlemeasurementprotocol.Register(reg); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Version: 1,
		Services: map[string]config.Service{"stream": {Provider: googlemeasurementprotocol.Provider,
			Options: map[string]string{"measurement_id": "G-TESTSTREAM1"}}},
		Credentials: map[string]config.Credential{"key": {Type: config.CredentialTypeEnv,
			Values: map[string]string{"api_secret": "TEST_MP_UNSET"}}},
		Connections: map[string]config.Connection{"listed": {Service: "stream", Credential: "key", Tools: []string{tool}}},
	}
	red := &redact.Redactor{}
	core := application.New(reg, cfg, secret.NewWith(func(string) string { return "" }, nil, nil, red), red)
	dir := t.TempDir()
	core.SetInvokeLog(invokelog.New(dir, 90), "cli", nil)

	sum := sha256.Sum256([]byte("synthetic"))
	hash := hex.EncodeToString(sum[:])
	arguments := func(ip string) json.RawMessage {
		return json.RawMessage(`{"client_id":"c","events":[{"name":"a"}],"user_data":{"sha256_email_address":["` + hash +
			`"]},"user_location":{"city":"canary-place"},"ip_override":"` + ip + `"}`)
	}
	for _, call := range []struct {
		ip        string
		confirmed bool
	}{{"192.0.2.7", false}, {"192.0.2.7", true}, {"canary-ip", true}} {
		_, err := core.Invoke(context.Background(), application.InvokeRequest{Operation: tool, Connection: "listed",
			Arguments: arguments(call.ip), Confirmed: call.confirmed})
		if err == nil || strings.Contains(err.Error(), "canary") || strings.Contains(err.Error(), hash) ||
			strings.Contains(err.Error(), call.ip) {
			t.Errorf("err = %v", err)
		}
	}

	files, err := filepath.Glob(filepath.Join(dir, "logs", "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, %v", files, err)
	}
	log, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(log), "\n") != 3 {
		t.Errorf("log = %s", log)
	}
	for _, value := range []string{hash, "canary", "192.0.2.7"} {
		if strings.Contains(string(log), value) {
			t.Errorf("%q in the log: %s", value, log)
		}
	}
}
