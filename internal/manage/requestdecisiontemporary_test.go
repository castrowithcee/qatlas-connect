package manage

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
)

func (w *decisionWorld) acceptFor(id string, span time.Duration, tools ...string) (RequestDecisionResult, error) {
	return w.svc.DecideRequest(context.Background(), w.proof, RequestDecision{
		RequestSelection: RequestSelection{Request: id, Tools: tools}, Action: RequestAccept, Mode: AcceptTemporary, Span: span})
}

// at sets the clock of the decisions.
func (w *decisionWorld) at(now time.Time) {
	src := w.svc.requests
	src.Now = func() time.Time { return now }
	w.svc = w.svc.WithRequests(src)
}

func (w *decisionWorld) offeredAt(conn string, at time.Time) []string {
	w.t.Helper()
	cfg := w.load()
	var out []string
	for _, tool := range decisionProvider.Tools {
		if cfg.ConnectionRefusal(conn, tool, at) == "" {
			out = append(out, tool.ID)
		}
	}
	return out
}

func until(span time.Duration) string { return LimitEnd(decisionEpoch, span) }

func temporary(tool string, span time.Duration) config.TemporaryTool {
	return config.TemporaryTool{Tool: tool, Until: until(span)}
}

func (w *decisionWorld) wantTemporary(conn string, want ...config.TemporaryTool) {
	w.t.Helper()
	if got := w.load().Connections[conn].TemporaryTools; !slices.Equal(got, want) {
		w.t.Errorf("temporary tools of %s = %v, want %v", conn, got, want)
	}
}

func TestAcceptForALimitedTimeChangesNeitherEffectsNorTools(t *testing.T) {
	for _, conn := range []string{"listed", "reader"} {
		w := newDecisionWorld(t, false)
		w.edit(conn, func(c *config.Connection) { c.BlockedTools = []string{"wiki.spaces.create"} })
		before, offered := w.load().Connections[conn], w.offeredAt(conn, decisionEpoch)
		id := w.request(conn, "wiki.admin.reset", "wiki.pages.delete", "wiki.pages.update")
		w.at(decisionEpoch.Add(5 * time.Minute))
		res, err := w.acceptFor(id, 30*time.Minute, "wiki.admin.reset", "wiki.pages.delete")
		if err != nil {
			t.Fatal(err)
		}
		// The span counts from the decision, not from the request.
		if res.Mode != AcceptTemporary || res.Until != until(35*time.Minute) || !slices.Equal(res.Remaining, []string{"wiki.pages.update"}) {
			t.Errorf("%s: result = %+v", conn, res)
		}
		w.wantTemporary(conn, temporary("wiki.admin.reset", 35*time.Minute), temporary("wiki.pages.delete", 35*time.Minute))
		after := w.load().Connections[conn]
		after.TemporaryTools = nil
		if !reflect.DeepEqual(after, before) {
			t.Errorf("%s: connection = %+v, want %+v", conn, after, before)
		}
		want := append(slices.Clone(offered), "wiki.admin.reset", "wiki.pages.delete")
		slices.Sort(want)
		if got := w.offeredAt(conn, decisionEpoch.Add(34*time.Minute)); !slices.Equal(got, want) {
			t.Errorf("%s: offered before the end = %v, want %v", conn, got, want)
		}
		if got := w.offeredAt(conn, decisionEpoch.Add(35*time.Minute)); !slices.Equal(got, offered) {
			t.Errorf("%s: offered at the end = %v, want %v", conn, got, offered)
		}
		log := w.log()
		if strings.Count(log, "config.request.accept") != 2 || strings.Count(log, "config.connection.change") != 1 || strings.Contains(log, "reason-text") {
			t.Errorf("%s: log = %s", conn, log)
		}
	}
}

func TestAcceptAPrefixForALimitedTime(t *testing.T) {
	w := newDecisionWorld(t, false)
	id := w.request("reader", "wiki.pages.*", "wiki.pages.update")
	p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id})
	if err != nil || !slices.Equal(p.Uncovered, []string{"wiki.pages.purge"}) || !p.At.Equal(decisionEpoch) {
		t.Errorf("preview = %+v, %v, want wiki.pages.purge named as not covered", p, err)
	}
	if _, err := w.acceptFor(id, time.Hour); err != nil {
		t.Fatal(err)
	}
	w.wantTemporary("reader", temporary("wiki.pages.*", time.Hour))
	if got := w.offeredAt("reader", decisionEpoch); slices.Contains(got, "wiki.pages.purge") || !slices.Contains(got, "wiki.pages.update") {
		t.Errorf("offered = %v", got)
	}
	// Named by its exact ID beside the prefix, the tool is offered and no longer reported.
	id = w.request("listed", "wiki.pages.*", "wiki.pages.purge")
	if p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id}); err != nil || len(p.Uncovered) != 0 {
		t.Errorf("preview = %+v, %v, want nothing left out", p, err)
	}
	if _, err := w.acceptFor(id, time.Hour); err != nil {
		t.Fatal(err)
	}
	w.wantTemporary("listed", temporary("wiki.pages.*", time.Hour), temporary("wiki.pages.purge", time.Hour))
}

func TestAcceptForALimitedTimeRefusesAnUnclearDecision(t *testing.T) {
	w := newDecisionWorld(t, false)
	add, remove := w.request("reader", "wiki.pages.delete"), w.removeRequest("listed", "wiki.pages.get")
	before := string(mustRead(t, w.store.Path()))
	for name, in := range map[string]RequestDecision{
		"no duration":       {RequestSelection: RequestSelection{Request: add}, Mode: AcceptTemporary},
		"negative duration": {RequestSelection: RequestSelection{Request: add}, Mode: AcceptTemporary, Span: -time.Minute},
		"with effects":      {RequestSelection: RequestSelection{Request: add}, Mode: AcceptAddEffects, Span: time.Minute},
		"no mode":           {RequestSelection: RequestSelection{Request: add}, Span: time.Minute},
		"removal":           {RequestSelection: RequestSelection{Request: remove}, Mode: AcceptTemporary, Span: time.Minute},
	} {
		in.Action = RequestAccept
		_, err := w.svc.DecideRequest(context.Background(), w.proof, in)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		wantDecisionCode(t, err, RequestCodeInvalid)
	}
	if got := string(mustRead(t, w.store.Path())); got != before || len(w.open()) != 2 {
		t.Error("a refused decision changed something")
	}
}

func TestAcceptForALimitedTimeApprovesOnlyItsOwnChange(t *testing.T) {
	w := newDecisionWorld(t, true)
	res, err := w.acceptFor(w.request("vaulted", "wiki.pages.delete"), time.Hour)
	if err != nil || res.Approval.State != ApprovalGranted {
		t.Fatalf("result = %+v, %v, want approved", res, err)
	}

	// An entry that came into the file by hand keeps the connection open, also one written after the preview.
	w = newDecisionWorld(t, true)
	id := w.request("vaulted", "wiki.pages.delete")
	if p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id}); err != nil || p.Prior != PriorClosed {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	w.edit("vaulted", func(c *config.Connection) {
		c.TemporaryTools = []config.TemporaryTool{temporary("wiki.admin.reset", 24*time.Hour)}
	})
	res, err = w.acceptFor(id, time.Hour)
	if err != nil || res.Approval.State != ApprovalStaysOpen || !res.Approval.OpenBefore {
		t.Fatalf("result = %+v, %v, want left open", res, err)
	}
	report, err := approval.Pending(w.load(), w.v)
	if _, open := OpenChange(report, "vaulted"); err != nil || !open {
		t.Errorf("Pending = %+v, %v, want vaulted still open", report, err)
	}

	w = newDecisionWorld(t, true)
	w.proof = AdminProof{}
	_, err = w.acceptFor(w.request("vaulted", "wiki.pages.delete"), time.Hour)
	wantDecisionCode(t, err, RequestCodeAdminRequired)
}

// A request to remove tools ends the temporary entries that offer them and leaves the rest of the connection.
func TestRemoveEndsTemporaryTools(t *testing.T) {
	tests := []struct {
		name, conn string
		entries    []config.TemporaryTool
		remove     []string
		mode       AcceptMode
		want       []config.TemporaryTool
		split      []string
		tools      []string
	}{
		{name: "exact in a list", conn: "listed", entries: []config.TemporaryTool{temporary("wiki.pages.delete", time.Hour)},
			remove: []string{"wiki.pages.delete"}, tools: []string{"wiki.pages.get"}},
		{name: "exact beside effects", conn: "reader", remove: []string{"wiki.pages.delete"},
			entries: []config.TemporaryTool{temporary("wiki.pages.delete", time.Hour), temporary("wiki.pages.update", time.Hour)},
			want:    []config.TemporaryTool{temporary("wiki.pages.update", time.Hour)}},
		{name: "prefix beside effects", conn: "reader", remove: []string{"wiki.pages.delete"},
			entries: []config.TemporaryTool{temporary("wiki.pages.*", time.Hour)}, split: []string{"wiki.pages.*"},
			want: []config.TemporaryTool{temporary("wiki.pages.update", time.Hour)}},
		{name: "prefix with a longer and a shorter entry", conn: "listed", remove: []string{"wiki.pages.delete"},
			entries: []config.TemporaryTool{temporary("wiki.pages.list", 2*time.Hour), temporary("wiki.pages.*", time.Hour),
				temporary("wiki.pages.update", time.Minute)}, split: []string{"wiki.pages.*"}, tools: []string{"wiki.pages.get"},
			want: []config.TemporaryTool{temporary("wiki.pages.list", 2*time.Hour), temporary("wiki.pages.update", time.Hour)}},
		{name: "whole prefix", conn: "listed", remove: []string{"wiki.pages.*"}, tools: []string{},
			entries: []config.TemporaryTool{temporary("wiki.pages.*", time.Hour), temporary("wiki.pages.purge", time.Hour)},
			split:   []string{"wiki.pages.*"}, want: []config.TemporaryTool{temporary("wiki.pages.purge", time.Hour)}},
		{name: "lasting and temporary at once", conn: "reader", remove: []string{"wiki.pages.get", "wiki.pages.delete"},
			mode: AcceptSwitchToList, tools: []string{"wiki.pages.list", "wiki.spaces.get"}, split: []string{"wiki.pages.*"},
			entries: []config.TemporaryTool{temporary("wiki.pages.*", time.Hour)},
			want:    []config.TemporaryTool{temporary("wiki.pages.update", time.Hour)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newDecisionWorld(t, false)
			w.edit(tt.conn, func(c *config.Connection) { c.TemporaryTools = tt.entries })
			id := w.removeRequest(tt.conn, tt.remove...)
			p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id})
			if err != nil || p.Switches != (tt.mode != "") || !slices.Equal(p.SplitPrefixes, tt.split) {
				t.Errorf("preview = %+v, %v", p, err)
			}
			w.mustDecide(id, RequestAccept, tt.mode)
			w.wantTemporary(tt.conn, tt.want...)
			conn := w.load().Connections[tt.conn]
			if !slices.Equal(conn.Tools, tt.tools) || (conn.Tools == nil) != (tt.tools == nil) || (conn.Effects == nil) != (tt.tools != nil) {
				t.Errorf("selection = tools %v, effects %v, want tools %v", conn.Tools, conn.Effects, tt.tools)
			}
		})
	}
}

func TestRemovingATemporaryToolApprovesInTheSameStepAndNeedsNoSwitch(t *testing.T) {
	w := newDecisionWorld(t, true)
	if _, err := w.acceptFor(w.request("vaulted", "wiki.pages.*"), time.Hour); err != nil {
		t.Fatal(err)
	}
	id := w.removeRequest("vaulted", "wiki.pages.delete")
	_, err := w.decide(id, RequestAccept, AcceptSwitchToList)
	wantDecisionCode(t, err, RequestCodeInvalid)
	if res := w.mustDecide(id, RequestAccept, ""); res.Approval.State != ApprovalGranted {
		t.Errorf("Approval = %+v, want approved", res.Approval)
	}
	w.wantTemporary("vaulted", temporary("wiki.pages.update", time.Hour))
}

// The check before saving compares the ends too: no other tool may gain or lose time.
func TestRemovalMustKeepTheOtherEnds(t *testing.T) {
	w := newDecisionWorld(t, false)
	w.edit("reader", func(c *config.Connection) {
		c.TemporaryTools = []config.TemporaryTool{temporary("wiki.pages.*", time.Hour)}
	})
	d, err := w.svc.openDecision(RequestSelection{Request: w.removeRequest("reader", "wiki.pages.delete")})
	if err != nil {
		t.Fatal(err)
	}
	plan := d.planRemove()
	if !d.removalHolds(plan) {
		t.Fatal("the plan does not hold")
	}
	for _, span := range []time.Duration{time.Hour - time.Second, time.Hour + time.Second} {
		conn := plan.cfg.Connections["reader"]
		conn.TemporaryTools = []config.TemporaryTool{temporary("wiki.pages.update", span)}
		plan.cfg.Connections["reader"] = conn
		if d.removalHolds(plan) {
			t.Errorf("an end after %s holds", span)
		}
	}
}
