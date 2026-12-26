package manage

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/accessrequest"
	"github.com/castrowithcee/qatlas-connect/internal/connlog"
	"github.com/castrowithcee/qatlas-connect/internal/invokelog"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// OpenRequests returns the requests newest first with their entries in the order of the provider's groups,
// and the reason of an agent cleaned: a known secret redacted, control characters escaped, cut at the bound.
func TestOpenRequestsCleansTheReasonAndOrdersEntries(t *testing.T) {
	w := newDecisionWorld(t, false)
	const known = "synthetic-known-secret-7d3a"
	w.svc = New(w.store, newFakeSecrets(), connlog.SurfaceTUI, redactorOf(known)).WithVaultProcessSupport(false).
		WithRequests(RequestSource{Queue: w.queue, Tools: w.tools, Now: w.svc.requests.Now})
	cfg := w.load()
	_, err := w.queue.Add(accessrequest.Env{Config: cfg, Tools: w.tools, Now: decisionEpoch}, accessrequest.Input{
		Connection: "reader", ConnectionID: cfg.Connections["reader"].ID, Reason: "use " + known + "\x1b[2J\nnow",
		Tools: []string{"wiki.spaces.create", "wiki.pages.update", "wiki.pages.delete"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.OpenRequests()
	if err != nil || len(got) != 1 {
		t.Fatalf("OpenRequests() = %v, %v", got, err)
	}
	r := got[0]
	if strings.Contains(r.Reason, known) || strings.ContainsAny(r.Reason, "\x1b\n") || !strings.Contains(r.Reason, `\u001b[2J\nnow`) {
		t.Errorf("reason = %q", r.Reason)
	}
	var order []string
	for _, e := range r.Entries {
		order = append(order, e.Tool)
	}
	if strings.Join(order, " ") != "wiki.pages.delete wiki.pages.update wiki.spaces.create" {
		t.Errorf("entries = %v", order)
	}
	if r.Entries[0].Group != "pages" || r.Entries[2].Group != "spaces" {
		t.Errorf("groups = %+v", r.Entries)
	}
}

// The wished name and the project of a request are cleaned like its reason.
func TestOpenRequestsRedactsTheWishedNameAndProject(t *testing.T) {
	w := newDecisionWorld(t, false)
	const known = "synthetic-known-secret-7d3a"
	w.svc = New(w.store, newFakeSecrets(), connlog.SurfaceTUI, redactorOf(known)).WithVaultProcessSupport(false).
		WithRequests(RequestSource{Queue: w.queue, Tools: w.tools, Now: w.svc.requests.Now})
	_, err := w.queue.Add(accessrequest.Env{Config: w.load(), Tools: w.tools, Now: decisionEpoch}, accessrequest.Input{
		Kind: accessrequest.KindCreateConnection, Connection: "x-" + known, Provider: "wiki",
		Tools: []string{"wiki.pages.get"}, Project: "/work/" + known,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.OpenRequests()
	if err != nil || len(got) != 1 {
		t.Fatalf("OpenRequests() = %v, %v", got, err)
	}
	if r := got[0]; strings.Contains(r.Connection+r.Project, known) {
		t.Errorf("request = %+v", r)
	}
}

func TestOpenRequestsWithoutASourceIsEmpty(t *testing.T) {
	w := newDecisionWorld(t, false)
	svc := New(w.store, newFakeSecrets(), connlog.SurfaceTUI, nil)
	if got, err := svc.OpenRequests(); err != nil || len(got) != 0 {
		t.Errorf("OpenRequests() = %v, %v", got, err)
	}
}

func redactorOf(values ...string) *redact.Redactor {
	r := &redact.Redactor{}
	r.Add(values...)
	return r
}

// Listing only hides what lapsed: it can be neither decided nor closed, and the next decision removes and
// logs it once.
func TestLapsedRequestsAreHiddenUntilTheNextWriteLogsThem(t *testing.T) {
	w := newDecisionWorld(t, true)
	create := w.createRequest("docs", "wiki.pages.get")
	expired := w.request("listed", "wiki.pages.update")
	w.saveConnection("docs-mine")
	later := decisionEpoch.Add(accessrequest.Lifetime)
	w.svc = w.svc.WithRequests(RequestSource{Queue: w.queue, Tools: w.tools, Now: func() time.Time { return later }})
	before := treeOf(t, w.dir)

	if got, err := w.svc.OpenRequests(); err != nil || len(got) != 0 {
		t.Fatalf("OpenRequests() = %v, %v, want none", got, err)
	}
	var refused *RequestDecisionError
	if _, err := w.svc.PreviewRequestDecision(RequestSelection{Request: expired}); !errors.As(err, &refused) ||
		refused.Code != RequestCodeNotFound {
		t.Errorf("PreviewRequestDecision() = %v, want not found", err)
	}
	if _, err := w.decide(expired, RequestDecline, ""); !errors.As(err, &refused) || refused.Code != RequestCodeNotFound {
		t.Errorf("DecideRequest() = %v, want not found", err)
	}
	if _, err := w.tui().CloseConnectionRequest(w.proof, create, "docs-mine"); !errors.As(err, &refused) ||
		refused.Code != RequestCodeNotFound {
		t.Errorf("CloseConnectionRequest() = %v, want not found", err)
	}
	if !reflect.DeepEqual(treeOf(t, w.dir), before) {
		t.Fatal("reading or refusing a lapsed request wrote something")
	}

	fresh, err := w.queue.Add(accessrequest.Env{Config: w.load(), Tools: w.tools, Now: later}, accessrequest.Input{
		Connection: "listed", ConnectionID: w.load().Connections["listed"].ID, Tools: []string{"wiki.pages.update"},
	})
	if err != nil || len(fresh.Events) != 3 {
		t.Fatalf("the next request reports %+v, %v, want both lapsed requests once", fresh.Events, err)
	}
}

// A decision removes and logs what lapsed beside the decided request, once.
func TestADecisionLogsWhatLapsedOnce(t *testing.T) {
	w := newDecisionWorld(t, true)
	w.createRequest("docs", "wiki.pages.get")
	kept := w.request("listed", "wiki.pages.update")
	w.saveConnection("docs")
	if got, err := w.svc.OpenRequests(); err != nil || len(got) != 1 {
		t.Fatalf("OpenRequests() = %v, %v, want the obsolete request hidden", got, err)
	}
	if strings.Contains(w.log(), invokelog.OperationRequestConnectionDrop) {
		t.Fatal("listing logged the drop")
	}
	if _, err := w.decide(kept, RequestDecline, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.OpenRequests(); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(w.log(), invokelog.OperationRequestConnectionDrop+`"`); n != 1 {
		t.Fatalf("the drop is logged %d times, want once:\n%s", n, w.log())
	}
}
