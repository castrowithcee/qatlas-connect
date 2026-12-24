package manage

import (
	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/secret"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// EntryAddresses names every further address of a service the plan creates or replaces, each with its purpose,
// masked and printable; "" for any other entry. A person sees where a foreign file would send a secret.
func (p *ImportPlan) EntryAddresses(e ImportEntry) string {
	if e.Section != ImportServices || e.Action == ImportActionSkip {
		return ""
	}
	service := p.cfg.Services[e.Name]
	if len(service.Addresses) == 0 {
		return ""
	}
	return approval.AddressesText(vault.Scope{Origin: service.BaseURL,
		Addresses: secret.AddressesOf(p.cfg.ServiceAddresses(service))})
}
