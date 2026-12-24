package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// offeredEverywhere reports whether search, tools, describe and invoke all offer operation on the connection
// "timed", and fails where they disagree or refuse for another reason than want.
func offeredEverywhere(t *testing.T, core *Core, operation string, want config.Refusal) bool {
	t.Helper()
	paths := map[string]bool{}
	search, err := core.Search(SearchRequest{Connection: "timed"})
	if err != nil {
		t.Fatal(err)
	}
	for _, hit := range search.Operations {
		paths["search"] = paths["search"] || hit.ID == operation
	}
	tools, err := core.Tools(SearchRequest{Connection: "timed"})
	if err != nil {
		t.Fatal(err)
	}
	for _, hit := range tools.Tools {
		paths["tools"] = paths["tools"] || hit.ID == operation
	}
	accept := func(path string, err error) {
		var refused *capability.UnsupportedError
		switch {
		case err == nil:
			paths[path] = true
		case !errors.As(err, &refused) || refused.Reason != want:
			t.Errorf("%s: %v, want the refusal %q", path, err, want)
		}
	}
	_, err = core.Describe(DescribeRequest{Operation: operation, Connection: "timed"})
	accept("describe", err)
	_, err = core.Invoke(context.Background(), InvokeRequest{Operation: operation, Connection: "timed",
		Arguments: json.RawMessage(`{"id":"7"}`), Confirmed: true})
	accept("invoke", err)
	count := 0
	for _, offered := range paths {
		if offered {
			count++
		}
	}
	if count != 0 && count != 4 {
		t.Errorf("%s: the paths disagree: %v", operation, paths)
	}
	return count == 4
}

// One core, as a running MCP server's calls share one configuration, offers a temporary tool until its end and
// refuses it from then on like any tool it does not offer; the connection's other tool is offered throughout.
func TestATemporaryToolIsOfferedOnEveryPathUntilItsEnd(t *testing.T) {
	for mode, tc := range map[string]struct {
		change func(*config.Connection)
		reason config.Refusal
	}{
		"effects": {func(c *config.Connection) { c.Effects = []config.Effect{config.EffectRead} }, config.RefusalEffect},
		"tools": {func(c *config.Connection) { c.Effects, c.Tools = nil, []string{"fake.pages.get"} },
			config.RefusalToolsList},
	} {
		for _, entry := range []string{"fake.pages.delete", "fake.pages.*"} {
			t.Run(mode+" "+entry, func(t *testing.T) {
				core, _ := testCore(t, []string{"timed"}, nil, true)
				conn := core.all.Connections["timed"]
				tc.change(&conn)
				conn.TemporaryTools = []config.TemporaryTool{{Tool: entry, Until: limit.Format(time.RFC3339)}}
				core.all.Connections["timed"] = conn

				for _, at := range []time.Time{limit.Add(-time.Second), limit, limit.Add(time.Hour)} {
					clockAt(core, at)
					if got := offeredEverywhere(t, core, "fake.pages.delete", tc.reason); got != at.Before(limit) {
						t.Errorf("at %v offered = %v", at, got)
					}
					if !offeredEverywhere(t, core, "fake.pages.get", "") {
						t.Errorf("at %v the connection's own tool is not offered", at)
					}
				}
			})
		}
	}
}

// The summary names a temporary tool until its end, and never says that a connection offers none while one runs.
func TestTheSummaryNamesATemporaryToolUntilItsEnd(t *testing.T) {
	core, _ := testCore(t, []string{"timed"}, nil, true)
	conn := core.all.Connections["timed"]
	conn.Effects, conn.Tools = nil, []string{}
	conn.TemporaryTools = []config.TemporaryTool{{Tool: "fake.pages.delete", Until: "2030-01-02T12:00:00+02:00"}}
	core.all.Connections["timed"] = conn

	clockAt(core, limit.Add(-time.Second))
	got := core.Connections("", nil).Connections[0]
	if got.Tools != ToolsListed || len(got.TemporaryTools) != 1 ||
		got.TemporaryTools[0] != (TemporaryToolRef{Tool: "fake.pages.delete", Until: "2030-01-02T10:00:00Z"}) {
		t.Errorf("before the end: %+v", got)
	}
	clockAt(core, limit)
	if got := core.Connections("", nil).Connections[0]; got.Tools != ToolsNone || got.TemporaryTools != nil {
		t.Errorf("at the end: %+v", got)
	}
}
