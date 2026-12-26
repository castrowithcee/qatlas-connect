package manage

import (
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func temporaryAt(tool string, end time.Time) config.TemporaryTool {
	return config.TemporaryTool{Tool: tool, Until: config.FormatActiveUntil(end)}
}

// approveAll approves every connection as it is configured.
func (w *decisionWorld) approveAll() {
	w.t.Helper()
	if _, err := approval.Approve(w.load(), w.v, nil); err != nil {
		w.t.Fatal(err)
	}
}

func (w *decisionWorld) waiting() []string {
	w.t.Helper()
	report, err := approval.Pending(w.load(), w.v)
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, c := range report.Open {
		names = append(names, c.Connection)
	}
	return names
}

// Expired temporary tools go with the next save that changes what is approved, and with it alone: a save that
// leaves the approval as it is keeps them, so it never opens the connection.
func TestSavingDropsExpiredTemporaryToolsWithTheApproval(t *testing.T) {
	expired := temporaryAt("wiki.pages.delete", decisionEpoch)
	running := temporaryAt("wiki.pages.update", decisionEpoch.Add(time.Hour))
	w := newDecisionWorld(t, true)
	for _, name := range []string{"vaulted", "reader"} {
		w.edit(name, func(c *config.Connection) { c.TemporaryTools = []config.TemporaryTool{expired, running} })
	}
	w.approveAll()

	save := func(change func(*config.Connection)) {
		t.Helper()
		before, rev, err := w.svc.Load()
		if err != nil {
			t.Fatal(err)
		}
		after := before.Clone()
		conn := after.Connections["vaulted"]
		change(&conn)
		after.Connections["vaulted"] = conn
		if _, err := w.svc.SaveConfig(grantedProof(t), before, after, rev); err != nil {
			t.Fatal(err)
		}
	}
	save(func(c *config.Connection) {
		c.Description, c.BlockedTools = "other words", []string{"wiki.spaces.create"}
	})
	if got := w.load().Connections["vaulted"].TemporaryTools; len(got) != 2 || len(w.waiting()) != 0 {
		t.Errorf("a save of the description left %v, open %v", got, w.waiting())
	}
	save(func(c *config.Connection) { c.Effects = []config.Effect{config.EffectRead, config.EffectCreate} })
	cfg := w.load()
	if got := cfg.Connections["vaulted"].TemporaryTools; !slices.Equal(got, []config.TemporaryTool{running}) {
		t.Errorf("a save that is approved left %v, want the one that runs", got)
	}
	if got := cfg.Connections["reader"].TemporaryTools; len(got) != 2 {
		t.Errorf("another connection was changed: %v", got)
	}
}

// Accepting a request drops an expired temporary tool and still approves the connection in the same step.
func TestAcceptingApprovesPastAnExpiredTemporaryTool(t *testing.T) {
	w := newDecisionWorld(t, true)
	w.edit("vaulted", func(c *config.Connection) {
		c.TemporaryTools = []config.TemporaryTool{temporaryAt("wiki.pages.delete", decisionEpoch)}
	})
	w.approveAll()
	res := w.mustDecide(w.request("vaulted", "wiki.pages.update"), RequestAccept, AcceptAddEffects)
	if res.Approval.State != ApprovalGranted || len(w.waiting()) != 0 || w.load().Connections["vaulted"].TemporaryTools != nil {
		t.Errorf("approval = %+v, open %v, entries %v", res.Approval, w.waiting(), w.load().Connections["vaulted"].TemporaryTools)
	}
}

// Switching a connection by effect to a tools list, by adding or by removing a tool, never lists a tool it only
// offers until an end; the entry itself stays.
func TestSwitchingToAListKeepsTemporaryToolsTemporary(t *testing.T) {
	entry := temporaryAt("wiki.pages.delete", decisionEpoch.Add(time.Hour))
	for name, decide := range map[string]func(w *decisionWorld){
		"accept": func(w *decisionWorld) {
			w.mustDecide(w.request("reader", "wiki.spaces.create"), RequestAccept, AcceptSwitchToList)
		},
		"remove": func(w *decisionWorld) {
			w.mustDecide(w.removeRequest("reader", "wiki.pages.get"), RequestAccept, AcceptSwitchToList)
		},
	} {
		w := newDecisionWorld(t, false)
		w.edit("reader", func(c *config.Connection) { c.TemporaryTools = []config.TemporaryTool{entry} })
		decide(w)
		conn := w.load().Connections["reader"]
		if conn.Tools == nil || slices.Contains(conn.Tools, entry.Tool) || !slices.Equal(conn.TemporaryTools, []config.TemporaryTool{entry}) {
			t.Errorf("%s: tools %v, temporary %v", name, conn.Tools, conn.TemporaryTools)
		}
		if !slices.Contains(w.offered("reader"), entry.Tool) {
			t.Errorf("%s: the temporary tool is no longer offered", name)
		}
	}
}
