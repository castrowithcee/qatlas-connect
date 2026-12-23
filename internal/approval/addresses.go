package approval

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// AddressField is the name of the field a FieldChange gives the address of a service with that purpose, which
// each such address has of its own.
func AddressField(purpose string) string { return "address " + Printable(purpose) }

// IsAddress reports whether the change is one of where the connection sends its secret: its endpoint or a
// further address of its service.
func (f FieldChange) IsAddress() bool { return f.Field == FieldOrigin || f.Purpose != "" }

// AddressText is an address of a service as a person may read it, "(none)" for none. Text that is no address is
// masked whole (see config.MaskAddress).
func AddressText(address string) string {
	if address == "" {
		return list(nil)
	}
	return OriginText(config.MaskAddress(address))
}

// AddressesText is every address of scope as a person may read it: its endpoint, then each further address
// after its purpose.
func AddressesText(scope vault.Scope) string {
	var texts []string
	for _, address := range scope.AllAddresses() {
		switch {
		case address.Purpose != "":
			texts = append(texts, Printable(address.Purpose)+" "+AddressText(address.Address))
		case address.Address != "":
			// A space in a base URL must not make its rest look like another address of this list.
			texts = append(texts, strings.ReplaceAll(OriginText(address.Address), " ", "%20"))
		}
	}
	return strings.Join(texts, ", ")
}

// addressFields lists the addresses that differ between before and after, sorted by purpose.
func addressFields(before, after vault.Scope) []FieldChange {
	var fields []FieldChange
	for _, purpose := range purposes(before, after) {
		was, now := addressOf(before, purpose), addressOf(after, purpose)
		if was == now {
			continue
		}
		b, a := AddressText(was), AddressText(now)
		fields = append(fields, FieldChange{Field: AddressField(purpose), Purpose: purpose, Before: b, After: a,
			CredentialsChanged: b == a})
	}
	return fields
}

// AddressFields names the fields of the further addresses of c, as approved or as configured now, sorted.
func AddressFields(c Change) []string {
	scopes := []vault.Scope{c.After}
	if c.Before != nil {
		scopes = append(scopes, *c.Before)
	}
	var fields []string
	for _, purpose := range purposes(scopes...) {
		fields = append(fields, AddressField(purpose))
	}
	return fields
}

// purposes returns the purposes of the further addresses of scopes, sorted.
func purposes(scopes ...vault.Scope) []string {
	var found []string
	for _, scope := range scopes {
		for _, address := range scope.Addresses {
			if !slices.Contains(found, address.Purpose) {
				found = append(found, address.Purpose)
			}
		}
	}
	slices.Sort(found)
	return found
}

// addressOf is the address of scope with that purpose, "" for none.
func addressOf(scope vault.Scope, purpose string) string {
	for _, address := range scope.Addresses {
		if address.Purpose == purpose {
			return address.Address
		}
	}
	return ""
}
