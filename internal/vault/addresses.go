package vault

import (
	"cmp"
	"encoding/json"
	"slices"
)

// ServiceAddress is one address a service has besides its endpoint: what it is for, as its provider names it,
// and the address, whose scheme says how the connection is encrypted.
type ServiceAddress struct {
	Purpose string `json:"purpose"`
	Address string `json:"address"`
}

// normalizedAddresses returns a sorted copy of addresses, or nil for none.
func normalizedAddresses(addresses []ServiceAddress) []ServiceAddress {
	if len(addresses) == 0 {
		return nil
	}
	out := slices.Clone(addresses)
	slices.SortFunc(out, func(a, b ServiceAddress) int {
		return cmp.Or(cmp.Compare(a.Purpose, b.Purpose), cmp.Compare(a.Address, b.Address))
	})
	return out
}

// AllAddresses returns every address the connection sends a secret to: Origin first, without a purpose and
// also when it is empty, then Addresses sorted by purpose.
func (s Scope) AllAddresses() []ServiceAddress {
	return append([]ServiceAddress{{Address: s.Origin}}, normalizedAddresses(s.Addresses)...)
}

// AddressKey is AllAddresses as one text that differs whenever a purpose or an address does.
func (s Scope) AddressKey() string {
	key, err := json.Marshal(s.AllAddresses())
	if err != nil {
		// Marshalling strings cannot fail.
		panic("vault: cannot encode the addresses of a scope: " + err.Error())
	}
	return string(key)
}

// SameAddresses reports whether s and o send a secret to the same addresses for the same purposes.
func (s Scope) SameAddresses(o Scope) bool { return slices.Equal(s.AllAddresses(), o.AllAddresses()) }
