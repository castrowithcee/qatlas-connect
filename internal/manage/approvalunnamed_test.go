package manage

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// unnamedChange approves a with targets that read like those configured but are others, so a is open and no field
// says why. It returns the configuration before that and the one that opened a.
func unnamedChange(t *testing.T, w approvalWorld) (approved, opened *config.Config) {
	t.Helper()
	with := func(targets ...string) *config.Config {
		cfg := w.base.Clone()
		conn := cfg.Connections["a"]
		conn.Targets = targets
		cfg.Connections["a"] = conn
		return cfg
	}
	approved, opened = with("x y"), with("x", "y")
	approveAll(t, w, approved)
	report, err := approval.Pending(opened, w.v)
	if err != nil {
		t.Fatal(err)
	}
	if c, open := OpenChange(report, "a"); !open || !c.Unnamed() {
		t.Fatalf("change = %+v, want a open without a named field", c)
	}
	return approved, opened
}

// No policy approves a change no field names, whether it was there before the save or came with it, and
// whether the connection was saved itself or only opened by the save.
func TestNoPolicyApprovesAnUnnamedChange(t *testing.T) {
	for _, policy := range []ApprovalPolicy{ApprovalSweepNewlyOpened, ApprovalDirectOnly} {
		for _, direct := range []string{"a", "b"} {
			for _, openBefore := range []bool{false, true} {
				w := newApprovalWorld(t)
				start, after := unnamedChange(t, w)
				if openBefore {
					start = after
				}
				res := ApproveAfterChange(context.Background(), w.v, SnapshotApprovals(w.v, start), after, direct, policy)
				if len(res.Approved) != 0 || !reflect.DeepEqual(w.open(t, after), []string{"a"}) {
					t.Errorf("policy %v, direct %s, open before %v: %+v, want a left open", policy, direct, openBefore, res)
				}
				if direct == "a" && (res.StayedOpen != "a" || !strings.Contains(res.StayReason, "no field names")) {
					t.Errorf("policy %v, open before %v: %+v, want the reason a stays open", policy, openBefore, res)
				}
			}
		}
	}
}

// Agreeing to certificates covers no change that was open unnamed before.
func TestConsentDoesNotCoverAnUnnamedChange(t *testing.T) {
	unnamed := approval.Change{Connection: "a", Before: &vault.Scope{}}
	certificates := approval.Change{Connection: "a", Before: &vault.Scope{},
		Fields: []approval.FieldChange{{Field: approval.FieldCACertificates}}}
	consent := &CertificateConsent{Connections: []string{"a"}}
	if !consent.covers(certificates, approval.Report{}) {
		t.Fatal("the consent does not cover the certificates it was given for")
	}
	if consent.covers(unnamed, approval.Report{}) ||
		consent.covers(certificates, approval.Report{Open: []approval.Change{unnamed}}) {
		t.Error("the consent covers an unnamed change")
	}
}
