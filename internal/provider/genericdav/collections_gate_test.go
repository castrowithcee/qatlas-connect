package genericdav

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-kit/redact"
)

func TestDeletingACollectionNeedsConfirmationAndAToolsList(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatal(err)
	}
	f := manageFake(t, nil)
	useTransport(t, f)
	freeLimiter(t, f.URL+"/dav/")
	reads := 0
	invokeWith := func(tools []string, confirmed bool) error {
		cfg := &config.Config{
			Version:     1,
			Services:    map[string]config.Service{"s": {Provider: Provider, BaseURL: f.URL + "/dav/"}},
			Credentials: map[string]config.Credential{"c": resolved("").Secrets},
			Connections: map[string]config.Connection{"main": {Service: "s", Credential: "c",
				Effects: config.Effects(), Tools: tools, Targets: []string{"calendar/work"}}},
		}
		secrets := secret.NewWith(func(name string) string {
			reads++
			return map[string]string{userEnv: userValue, passEnv: passValue}[name]
		}, nil, nil, nil)
		core := application.New(reg, cfg, secrets, &redact.Redactor{})
		_, err := core.Invoke(context.Background(), application.InvokeRequest{Operation: calendarsDelete.ID,
			Connection: "main", Confirmed: confirmed, Arguments: json.RawMessage(`{"calendar":"work","name":"Work"}`)})
		return err
	}
	if err := invokeWith(nil, true); err == nil || len(f.requests()) != 0 {
		t.Fatalf("without a tools list: %v", err)
	}
	reads = 0
	err := invokeWith([]string{calendarsDelete.ID}, false)
	if err == nil || len(f.requests()) != 0 || reads != 0 {
		t.Fatalf("unconfirmed: %v, secret reads = %d, requests = %+v", err, reads, f.requests())
	}
	if err := invokeWith([]string{calendarsDelete.ID}, true); err != nil || len(manageWrites(f)) != 1 {
		t.Fatalf("confirmed: %v", err)
	}
}
