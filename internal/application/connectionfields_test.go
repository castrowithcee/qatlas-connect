package application

import (
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// The core hands out a connection exactly as the configuration resolves it.
func TestCoreConnectionResolvesAsTheConfiguration(t *testing.T) {
	cfg := &config.Config{
		Services: map[string]config.Service{"svc": {Provider: "p", BaseURL: "https://a.example.test",
			Options: map[string]string{"o": "1"}, CACertificates: "pem"}},
		Credentials: map[string]config.Credential{"key": {Type: config.CredentialTypeVault},
			"payload": {Type: config.CredentialTypeVault, Forward: true, Fields: []string{"f"}}},
		Connections: map[string]config.Connection{"work": {ID: "id-1", Service: "svc", Credential: "key",
			Targets: []string{"a"}, Exclude: []string{"c"}, Tools: []string{"p.get"}, Paths: []string{"~/p"},
			Files: config.Files{Read: []string{"~/r"}}, ForwardSecrets: []string{"payload"}, Disabled: true,
			ActiveUntil: "2030-01-02T03:04:05Z", ServiceAccount: "sa@example.test"}},
	}
	got, err := (&Core{config: cfg}).connection("work")
	if err != nil {
		t.Fatal(err)
	}
	want, err := cfg.ResolveForApproval("work", "")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("connection() = %+v, want %+v (%v)", got, want, err)
	}
}
