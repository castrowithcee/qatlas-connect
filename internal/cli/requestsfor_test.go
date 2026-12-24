package cli

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/manage"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

var requestsForNow = time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)

const requestsForEnd = "2026-11-20T09:30:00Z"

func requestsConnection(t *testing.T, path, name string) config.Connection {
	t.Helper()
	cfg, err := config.Load(path, sharedRegistry())
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Connections[name]
}

// forWorld is priorWorld at requestsForNow with the given selection of the connection, approved.
func forWorld(t *testing.T, selection string) (string, *Options, *vault.Vault) {
	t.Helper()
	dir, opts, v := priorWorld(t)
	opts.clock = func() time.Time { return requestsForNow }
	priorNow = opts.clock
	t.Cleanup(func() { priorNow = time.Now })
	data := strings.Replace(priorConfig, "effects: [read]", selection, 1)
	if err := os.WriteFile(configIn(dir), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	approvePrior(t, dir, v)
	return dir, opts, v
}

var forSelections = []string{"effects: [read]", "tools: [bookstack.pages.list]"}

// --for offers the tools until the end it names before and after, on both kinds of connection, and changes
// neither the effects nor the tools list.
func TestRequestsApproveForALimitedTime(t *testing.T) {
	for _, selection := range forSelections {
		dir, opts, v := forWorld(t, selection)
		before := requestsConnection(t, configIn(dir), "wiki")
		id := priorRequest(t, dir, "wiki", accessrequest.KindAddTools, "bookstack.pages.delete")
		doc, stderr := priorAccept(t, opts, dir, id, []string{"--for", "30m"})
		if doc.Mode != "temporary" || doc.Until != requestsForEnd || doc.Approval.State != "approved" {
			t.Errorf("%s: %+v", selection, doc)
		}
		for _, want := range []string{"offers bookstack.pages.delete on connection wiki until " + manage.LimitText(requestsForEnd),
			"every other tool stays as it is", "approved in the same step"} {
			if !strings.Contains(stderr, want) {
				t.Errorf("%s: stderr %q, want %q", selection, stderr, want)
			}
		}
		after := requestsConnection(t, configIn(dir), "wiki")
		if !slices.Equal(after.Effects, before.Effects) || !slices.Equal(after.Tools, before.Tools) ||
			!slices.Equal(after.TemporaryTools, []config.TemporaryTool{{Tool: "bookstack.pages.delete", Until: requestsForEnd}}) {
			t.Errorf("%s: connection = %+v", selection, after)
		}
		if priorStillOpen(t, dir, v, "wiki") {
			t.Errorf("%s: the connection is open", selection)
		}
	}
}

// A request to remove a tool offered for a limited time ends that and needs no --as.
func TestRequestsApproveEndsATemporaryTool(t *testing.T) {
	for _, selection := range forSelections {
		dir, opts, _ := forWorld(t, selection+"\n    temporary_tools: [{tool: bookstack.pages.delete, until: "+requestsForEnd+"}]")
		before := requestsConnection(t, configIn(dir), "wiki")
		id := priorRequest(t, dir, "wiki", accessrequest.KindRemoveTools, "bookstack.pages.delete")
		if doc, _ := priorAccept(t, opts, dir, id, nil); doc.Until != "" || doc.Mode != "" || doc.Approval.State != "approved" {
			t.Errorf("%s: %+v", selection, doc)
		}
		after := requestsConnection(t, configIn(dir), "wiki")
		if len(after.TemporaryTools) != 0 || !slices.Equal(after.Effects, before.Effects) || !slices.Equal(after.Tools, before.Tools) {
			t.Errorf("%s: connection = %+v", selection, after)
		}
	}
}

func TestRequestsApproveRefusesAnUnclearDuration(t *testing.T) {
	cfgPath, effects, listed := requestsFixture(t)
	before, _ := os.ReadFile(cfgPath)
	for _, k := range []struct {
		args []string
		want string
	}{
		{[]string{listed, "--for", ""}, "not a duration"},
		{[]string{listed, "--for", "0m"}, "not a duration"},
		{[]string{listed, "--for", "soon"}, "not a duration"},
		{[]string{effects, "--for", "30m", "--as", "effect"}, "exclude each other"},
		{[]string{effects, "--for", "30m", "--as", "tools"}, "exclude each other"},
		{[]string{effects}, "--for 30m"},
	} {
		code, stdout, stderr := runWithInput(t, &Options{}, "", append([]string{"requests", "approve", "--config", cfgPath}, k.args...)...)
		if code != exitUsage || stdout != "" || !strings.Contains(stderr, "invalid-request") || !strings.Contains(stderr, k.want) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q", k.args, code, stdout, stderr, k.want)
		}
	}
	if after, _ := os.ReadFile(cfgPath); string(after) != string(before) {
		t.Error("a refused decision changed the configuration")
	}

	cfgPath, effects, _ = removeRequestsFixture(t)
	code, _, stderr := runWithInput(t, &Options{}, "", "requests", "approve", effects, "--for", "30m", "--config", cfgPath)
	if code != exitUsage || !strings.Contains(stderr, "--for does not apply") {
		t.Errorf("--for on a request to remove: exit %d, stderr %q", code, stderr)
	}
}

// Without a terminal, so without a person, the duration changes nothing.
func TestRequestsApproveForNeedsATerminal(t *testing.T) {
	cfgPath, _, listed := requestsFixture(t)
	withInteractive(t, false)
	code, _, stderr := runWithInput(t, &Options{}, "", "requests", "approve", listed, "--for", "30m", "--config", cfgPath)
	if code != exitUsage || !strings.Contains(stderr, "admin-required") || len(requestsConnection(t, cfgPath, "listed").TemporaryTools) != 0 {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
