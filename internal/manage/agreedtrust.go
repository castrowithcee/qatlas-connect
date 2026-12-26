package manage

import (
	"maps"
	"slices"
	"sync"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// agreedTrust holds, per set of addresses of a service (vault.Scope.AddressKey), the extra certificates a person
// agreed to last in this process. It stands in for an approval until the first connection of the service has
// one. It is never written anywhere, and only the answer to a question fills it (see Service.Agree).
type agreedTrust struct {
	mu          sync.Mutex
	byAddresses map[string][]string
}

// holds reports whether a person agreed to exactly the extra certificates of scope for its addresses.
func (a *agreedTrust) holds(scope vault.Scope) bool {
	if a == nil || len(scope.CACertificates) == 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Equal(a.byAddresses[scope.AddressKey()], scope.Normalized().CACertificates)
}

// at returns the digests of the extra certificates a person agreed to for the addresses of scope.
func (a *agreedTrust) at(scope vault.Scope) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.byAddresses[scope.AddressKey()])
}

func (a *agreedTrust) drop(scope vault.Scope) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.byAddresses, scope.AddressKey())
}

// forget drops what a save from before to after took from a service.
func (a *agreedTrust) forget(before, after *config.Config) {
	if a == nil || before == nil {
		return
	}
	for name := range before.Services {
		was := serviceTrust(before, name)
		kept := slices.ContainsFunc(slices.Collect(maps.Keys(after.Services)), func(other string) bool {
			return sameTrust(serviceTrust(after, other), was)
		})
		if !kept && a.holds(was) {
			a.drop(was)
		}
	}
}

// Agree remembers, for this process only, a yes to the question about consent: the next connection saved for
// exactly those addresses and those certificates is approved, and its targets can be read before. Where the yes
// approves a connection itself, or once such a connection is approved, that approval holds the certificates and
// nothing is remembered. The last answer for the same addresses counts. Only a surface that asked a person at
// hand may call it.
func (s *Service) Agree(proof AdminProof, consent CertificateConsent) error {
	if err := demandProof(s.vault(), proof); err != nil {
		return err
	}
	s.agree(consent)
	return nil
}

// agree is Agree after a save the core made itself.
func (s *Service) agree(consent CertificateConsent) {
	if len(consent.trust.CACertificates) == 0 {
		return
	}
	if len(consent.Connections) > 0 {
		s.agreed.drop(consent.trust)
		return
	}
	s.agreed.mu.Lock()
	defer s.agreed.mu.Unlock()
	s.agreed.byAddresses[consent.trust.AddressKey()] = consent.trust.Normalized().CACertificates
}

// ApproveSaved is ApproveAfterChange with ApprovalSweepNewlyOpened for a surface that asks: certificates the
// person agreed to in this process count for direct.
func (s *Service) ApproveSaved(proof AdminProof, v *vault.Vault, before ApprovalSnapshot, saved *config.Config,
	direct string) ApprovalResult {
	if err := demandProof(v, proof); err != nil {
		return ApprovalResult{ApproveErr: err}
	}
	res := approveAfterChange(v, saved,
		approvalRule{before: before, direct: direct, policy: ApprovalSweepNewlyOpened, agreed: s.agreed})

	if slices.Contains(res.Approved, direct) {
		if trust := serviceTrust(saved, saved.Connections[direct].Service); s.agreed.holds(trust) {
			s.agreed.drop(trust)
		}
	}
	return res
}
