package manage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// priorKinds are the two requests that change a connection: offering tools and removing them.
var priorKinds = []struct {
	name    string
	request func(w *decisionWorld, conn string) string
	mode    AcceptMode
	changed func(c config.Connection) bool
}{
	{"offer", func(w *decisionWorld, conn string) string { return w.request(conn, "wiki.pages.delete") }, AcceptAddEffects,
		func(c config.Connection) bool {
			return len(c.Effects) > 0 && c.Effects[len(c.Effects)-1] == config.EffectDelete
		}},
	{"remove", func(w *decisionWorld, conn string) string { return w.removeRequest(conn, "wiki.pages.get") }, AcceptSwitchToList,
		func(c config.Connection) bool { return c.Tools != nil && len(c.Effects) == 0 }},
}

// addForeignConnection saves a connection that was never approved and has an address of its own.
func (w *decisionWorld) addForeignConnection() {
	w.t.Helper()
	cfg := w.load()
	cfg.Services["other"] = config.Service{Provider: "wiki", BaseURL: "https://other.example.test"}
	cfg.Connections["foreign"] = config.Connection{Service: "other", Credential: "vcred", Effects: []config.Effect{config.EffectRead}}
	if err := w.store.Save(cfg); err != nil {
		w.t.Fatal(err)
	}
}

func (w *decisionWorld) wantOpenAfterAccept(kind int, conn string) {
	w.t.Helper()
	k := priorKinds[kind]
	id := k.request(w, conn)
	p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id})
	if err != nil || !p.ApprovalExpected || p.Prior != PriorOpen {
		w.t.Fatalf("%s: preview = %+v, %v, want ApprovalExpected and open before", k.name, p, err)
	}
	res := w.mustDecide(id, RequestAccept, k.mode)
	if res.Approval.State != ApprovalStaysOpen || !res.Approval.OpenBefore || res.Approval.Detail == "" {
		w.t.Fatalf("%s: Approval = %+v, want open with the reason that it was open before", k.name, res.Approval)
	}
	if !k.changed(w.load().Connections[conn]) {
		w.t.Errorf("%s: the change of the request was not saved: %+v", k.name, w.load().Connections[conn])
	}
	report, err := approval.Pending(w.load(), w.v)
	if _, open := OpenChange(report, conn); err != nil || !open {
		w.t.Errorf("%s: Pending = %+v, %v, want %s still open", k.name, report, err, conn)
	}
	resolved, err := w.load().Resolve(conn, "")
	if err != nil {
		w.t.Fatal(err)
	}
	var refused *secret.ApprovalRequiredError
	_, err = secret.NewWith(func(string) string { return "" }, nil, nil, nil).WithVault(w.v, nil).Resolve(
		secret.ForConnection(context.Background(), resolved), "vcred", resolved.Secrets, "token")
	if !errors.As(err, &refused) {
		w.t.Errorf("%s: Resolve() = %v, want approval-required", k.name, err)
	}
}

func TestAcceptLeavesAnAlreadyOpenNewConnectionOpen(t *testing.T) {
	for kind := range priorKinds {
		w := newDecisionWorld(t, true)
		w.addForeignConnection()
		w.wantOpenAfterAccept(kind, "foreign")
	}
}

func TestAcceptLeavesAHandWidenedConnectionOpen(t *testing.T) {
	for kind := range priorKinds {
		w := newDecisionWorld(t, true)
		w.edit("vaulted", func(c *config.Connection) { c.Effects = append(c.Effects, config.EffectUpdate) })
		w.wantOpenAfterAccept(kind, "vaulted")
	}
}

func TestAcceptApprovesAConnectionThatWasNotOpen(t *testing.T) {
	for _, k := range priorKinds {
		w := newDecisionWorld(t, true)
		id := k.request(w, "vaulted")
		p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id})
		if err != nil || !p.ApprovalExpected || p.Prior != PriorClosed {
			t.Fatalf("%s: preview = %+v, %v, want closed before", k.name, p, err)
		}
		if res := w.mustDecide(id, RequestAccept, k.mode); res.Approval.State != ApprovalGranted || res.Approval.OpenBefore {
			t.Errorf("%s: Approval = %+v, want approved", k.name, res.Approval)
		}
	}
}

// A locked vault cannot say whether the connection is open: the preview says so and the outcome stays the
// one of a vault that cannot approve.
func TestLockedVaultLeavesThePriorStateUnknown(t *testing.T) {
	for _, k := range priorKinds {
		w := newDecisionWorld(t, true)
		w.svc = w.svc.WithSecrets(&fakeSecrets{entries: map[string]string{}, vault: vault.New(w.dir)})
		id := k.request(w, "vaulted")
		p, err := w.svc.PreviewRequestDecision(RequestSelection{Request: id})
		if err != nil || !p.ApprovalExpected || p.Prior != PriorUnknown {
			t.Fatalf("%s: preview = %+v, %v, want unknown", k.name, p, err)
		}
		res := w.mustDecide(id, RequestAccept, k.mode)
		if res.Approval.State != ApprovalStaysOpen || res.Approval.OpenBefore || res.Approval.Detail != "the vault is not unlocked here" {
			t.Errorf("%s: Approval = %+v, want the old outcome of a locked vault", k.name, res.Approval)
		}
	}
}

// addSecretlessConnection saves a connection whose vault credential has no secret in the vault yet.
func (w *decisionWorld) addSecretlessConnection() {
	w.t.Helper()
	cfg := w.load()
	cfg.Credentials["empty"] = config.Credential{Provider: "wiki", Type: config.CredentialTypeVault}
	cfg.Connections["secretless"] = config.Connection{Service: "svc", Credential: "empty", Effects: []config.Effect{config.EffectRead}}
	if err := w.store.Save(cfg); err != nil {
		w.t.Fatal(err)
	}
}

func TestAcceptWithoutAStoredSecretNeedsNoApproval(t *testing.T) {
	accepts := map[string]func(w *decisionWorld) (RequestDecisionResult, error){
		"for a limited time": func(w *decisionWorld) (RequestDecisionResult, error) {
			return w.acceptFor(w.request("secretless", "wiki.pages.delete"), time.Hour)
		},
	}
	for _, k := range priorKinds {
		accepts[k.name] = func(w *decisionWorld) (RequestDecisionResult, error) {
			return w.mustDecide(k.request(w, "secretless"), RequestAccept, k.mode), nil
		}
	}
	for name, accept := range accepts {
		w := newDecisionWorld(t, true)
		w.addSecretlessConnection()
		res, err := accept(w)
		if err != nil || res.Approval != (RequestApproval{State: ApprovalNotNeeded}) {
			t.Errorf("%s: Approval = %+v, %v, want none needed", name, res.Approval, err)
		}
		report, err := approval.Pending(w.load(), w.v)
		if err != nil || len(report.Open) != 0 {
			t.Errorf("%s: Pending = %+v, %v, want nothing open", name, report, err)
		}
	}
}

// Without a stored secret nothing is open either, but a locked vault cannot say so.
func TestLockedVaultWithoutAStoredSecretStaysOpen(t *testing.T) {
	w := newDecisionWorld(t, true)
	w.addSecretlessConnection()
	w.svc = w.svc.WithSecrets(&fakeSecrets{entries: map[string]string{}, vault: vault.New(w.dir)})
	res := w.mustDecide(w.request("secretless", "wiki.pages.delete"), RequestAccept, AcceptAddEffects)
	if res.Approval.State != ApprovalStaysOpen || res.Approval.Detail == "" {
		t.Errorf("Approval = %+v, want open with a reason", res.Approval)
	}
}

// An approval that fails after the change was saved is still reported.
func TestFailedApprovalOfAClosedConnectionStaysOpen(t *testing.T) {
	w := newDecisionWorld(t, true)
	cfg := w.load()
	before := SnapshotApprovals(w.v, cfg)
	connection := cfg.Connections["vaulted"]
	connection.Effects = append(connection.Effects, config.EffectUpdate)
	cfg.Connections["vaulted"] = connection
	var result RequestDecisionResult
	w.svc.approveAccepted(context.Background(), AdminProof{}, before, cfg, "vaulted", PriorClosed, &result)
	if result.Approval.State != ApprovalStaysOpen || !strings.Contains(result.Approval.Detail, "approving failed") {
		t.Errorf("Approval = %+v, want the failure", result.Approval)
	}
}
