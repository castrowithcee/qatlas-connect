package vault

import (
	"errors"
	"slices"
	"testing"
)

// A scope without CA certificates keeps the fingerprint it had before they existed, whether the list is
// missing or empty; the value was computed from the canonical form of that time.
func TestFingerprintWithoutCertificatesIsUnchanged(t *testing.T) {
	const want = "4e83b7a5c7201175c9e37bccbfb39049023b62d0e8d15ea98e0e2205ca0e928a"
	empty := wikiScope()
	empty.CACertificates = []string{}
	for _, scope := range []Scope{wikiScope(), empty} {
		if got := fingerprintWith(legacyFingerprintLabel, scope, "id-1"); got != want {
			t.Fatalf("Fingerprint() = %s, want %s", got, want)
		}
	}
}

// Adding, changing and removing a CA certificate each needs an approval; their order does not matter.
func TestApprovalCoversTheCertificates(t *testing.T) {
	lowWorkFactor(t)
	v := New(t.TempDir())
	if err := v.Set("wiki-reader", "token", "synthetic-token", offering("s3cret-phrase")); err != nil {
		t.Fatalf("Set() = %v", err)
	}
	with := wikiScope()
	with.CACertificates = []string{"aa01", "bb02"}
	if err := v.Approve([]Scope{with}); err != nil {
		t.Fatalf("Approve() = %v", err)
	}
	reordered := wikiScope()
	reordered.CACertificates = []string{"bb02", "aa01"}
	if err := v.CheckApproval(reordered); err != nil {
		t.Errorf("CheckApproval() of the same certificates = %v", err)
	}
	added, changed := wikiScope(), wikiScope()
	added.CACertificates = []string{"aa01", "bb02", "cc03"}
	changed.CACertificates = []string{"aa01", "cc03"}
	for name, scope := range map[string]Scope{"added": added, "changed": changed, "removed": wikiScope()} {
		if err := v.CheckApproval(scope); !errors.Is(err, ErrApprovalRequired) {
			t.Errorf("CheckApproval() with the certificates %s = %v, want ErrApprovalRequired", name, err)
		}
	}
	approvals, err := v.Approvals()
	if err != nil || len(approvals["wiki"].Scope.CACertificates) != 2 {
		t.Errorf("stored approval = %+v, %v, want its certificates kept for the change view", approvals["wiki"], err)
	}
}

// An agent token covers no change of the certificates its model was approved with.
func TestTokenCoverNeedsTheSameCertificates(t *testing.T) {
	model := Approval{Scope: wikiScope(), CredentialID: "id-1"}
	model.Scope.CACertificates = []string{"aa01"}
	if gaps := coverGaps(model, model.Scope, "id-1", nil); len(gaps) != 0 {
		t.Fatalf("gaps of the model itself = %q", gaps)
	}
	for _, certificates := range [][]string{nil, {"aa01", "bb02"}, {"bb02"}} {
		change := model.Scope
		change.CACertificates = certificates
		if gaps := coverGaps(model, change, "id-1", nil); !slices.Equal(gaps, []string{GapService}) {
			t.Errorf("gaps with certificates %q = %q, want the service", certificates, gaps)
		}
	}
}
