package genericdav

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// TestConnectionIsSetUpAndUsedThroughTheCore follows what a surface does for a new connection: it registers
// the provider, offers the collections of the server while the connection has no target, tests the
// connection, and then reads and changes through the application core with the tools of a profile.
func TestConnectionIsSetUpAndUsedThroughTheCore(t *testing.T) {
	reg := capability.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatalf("Register() = %v", err)
	}
	report := multistatus(objectXML(eventPath, "e1", "c:calendar-data", eventData))
	f := writeFake(t, map[string]reply{"REPORT " + calHome + "work/": {207, report, ""}})
	useTransport(t, f)
	freeLimiter(t, f.URL+"/dav/")
	red := &redact.Redactor{}
	checkSetup(t, reg, f, red)
	meta, _ := reg.ProviderMetadata(Provider)
	cfg := &config.Config{
		Version:  1,
		Services: map[string]config.Service{"dav": {Provider: Provider, BaseURL: f.URL + "/dav/"}},
		Credentials: map[string]config.Credential{"dav": {Type: config.CredentialTypeEnv,
			Values: map[string]string{roleUsername: userEnv, rolePassword: passEnv}}},
		Connections: map[string]config.Connection{"office": {Service: "dav", Credential: "dav",
			Targets: []string{"calendar/work"}, Tools: meta.Profiles[1].Tools}},
	}
	checkCore(t, application.New(reg, cfg, resolver(red), red), f)
}

// checkSetup offers the collections without a target and tests the connection.
func checkSetup(t *testing.T, reg *capability.Registry, f *fake, red *redact.Redactor) {
	t.Helper()
	ctx := context.Background()
	var offered []string
	for _, kind := range []string{"calendar", "addressbook"} {
		page, err := reg.ListTargets(ctx, resolved(f.URL+"/dav/"), resolver(red), red, config.TargetListRequest{Kind: kind})
		if err != nil {
			t.Fatalf("targets of %s = %v", kind, err)
		}
		for _, entry := range page.Entries {
			offered = append(offered, entry.Target)
		}
	}
	if strings.Join(offered, " ") != "calendar/free calendar/tasks calendar/work addressbook/main" {
		t.Errorf("offered targets = %v", offered)
	}
	if class, err := reg.TestConnection(ctx, resolved(f.URL+"/dav/", "calendar/work", "addressbook/main"), resolver(red),
		red); err != nil || class != provider.ClassOK {
		t.Errorf("test = %q, %v", class, err)
	}
}

// checkCore reads, then changes only after the confirmation, and never deletes through a profile.
func checkCore(t *testing.T, core *application.Core, f *fake) {
	t.Helper()
	call := func(operation, arguments string, confirmed bool) (application.InvokeResponse, error) {
		return core.Invoke(context.Background(), application.InvokeRequest{Operation: operation, Connection: "office",
			Arguments: json.RawMessage(arguments), Confirmed: confirmed})
	}
	listed, err := call("dav.events.list", `{"calendar":"work","start":"2026-03-01T00:00:00Z","end":"2026-04-01T00:00:00Z"}`, false)
	if err != nil || !strings.Contains(string(listed.Result), "Standup") {
		t.Fatalf("list = %s, %v", listed.Result, err)
	}
	var unconfirmed *application.ConfirmationRequiredError
	if _, err = call("dav.events.update", updateEvent, false); !errors.As(err, &unconfirmed) || len(writes(f)) != 0 {
		t.Fatalf("update without confirmation = %v, writes = %+v", err, writes(f))
	}
	if _, err = call("dav.events.update", updateEvent, true); err != nil {
		t.Fatalf("update = %v", err)
	}
	if sent := writes(f); len(sent) != 1 || sent[0].method != http.MethodPut || sent[0].ifMatch != `"e1"` {
		t.Errorf("writes = %+v", sent)
	}
	if _, err = call("dav.events.delete", deleteEvent, true); err == nil || len(writes(f)) != 1 {
		t.Errorf("delete without a tools list entry = %v, writes = %+v", err, writes(f))
	}
}
