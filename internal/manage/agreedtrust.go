package manage

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// agreedTrust holds, per address, the extra certificates a person agreed to last in this process. It stands in
// for an approval until the first connection of the service has one. It is never written anywhere, and only the
// answer to a question fills it (see Service.Agree).
type agreedTrust struct {
	mu       sync.Mutex
	byOrigin map[string][]string
}

// holds reports whether a person agreed to exactly the extra certificates of scope for its address.
func (a *agreedTrust) holds(scope vault.Scope) bool {
	if a == nil || len(scope.CACertificates) == 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Equal(a.byOrigin[scope.Origin], scope.Normalized().CACertificates)
}

func (a *agreedTrust) drop(origin string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.byOrigin, origin)
}

// forget drops what a save from before to after took from a service.
func (a *agreedTrust) forget(before, after *config.Config) {
	if a == nil || before == nil {
		return
	}
	for name := range before.Services {
		was := serviceTrust(before, name)
		kept := slices.ContainsFunc(slices.Collect(maps.Keys(after.Services)), func(other string) bool {
			now := serviceTrust(after, other)
			return now.Origin == was.Origin && slices.Equal(now.CACertificates, was.CACertificates)
		})
		if !kept && a.holds(was) {
			a.drop(was.Origin)
		}
	}
}

// Agree remembers, for this process only, a yes to the question about consent: the next connection saved for
// exactly that address and those certificates is approved, and its targets can be read before. Where the yes
// approves a connection itself, or once such a connection is approved, that approval holds the certificates and
// nothing is remembered. The last answer for an address counts. Only a surface that asked a person at hand may call it.
func (s *Service) Agree(consent CertificateConsent) {
	if len(consent.digests) == 0 {
		return
	}
	if len(consent.Connections) > 0 {
		s.agreed.drop(consent.origin)
		return
	}
	s.agreed.mu.Lock()
	defer s.agreed.mu.Unlock()
	s.agreed.byOrigin[consent.origin] = vault.Scope{CACertificates: consent.digests}.Normalized().CACertificates
}

// ApproveSaved is ApproveAfterChange with ApprovalSweepNewlyOpened for a surface that asks: certificates the
// person agreed to in this process count for direct.
func (s *Service) ApproveSaved(ctx context.Context, v *vault.Vault, before ApprovalSnapshot, saved *config.Config,
	direct string) ApprovalResult {
	res := approveAfterChange(ctx, v, saved,
		approvalRule{before: before, direct: direct, policy: ApprovalSweepNewlyOpened, agreed: s.agreed})
	if slices.Contains(res.Approved, direct) {
		if trust := serviceTrust(saved, saved.Connections[direct].Service); s.agreed.holds(trust) {
			s.agreed.drop(trust.Origin)
		}
	}
	return res
}
