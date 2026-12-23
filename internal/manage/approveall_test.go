package manage

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/approval"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Two addresses that look the same once masked stand apart, and neither shows its credentials or steers a
// terminal.
func TestNewAddressesKeepsMaskedAddressesApart(t *testing.T) {
	change := func(name, password string) approval.Change {
		return approval.Change{Connection: name, New: true,
			After: vault.Scope{Origin: "https://user:" + password + "@wiki.example.invalid/\x1b[2J\u202e"}}
	}
	got := newAddresses(nil, []approval.Change{change("one", "canary-a"), change("two", "canary-b"), change("three", "canary-a")})
	if len(got) != 2 || len(got[0].Connections) != 2 || len(got[1].Connections) != 1 {
		t.Fatalf("addresses = %+v, want one for each raw address", got)
	}
	for _, address := range got {
		if strings.ContainsAny(address.Address, "\x1b\u202e") || strings.Contains(address.Address, "canary") {
			t.Errorf("address is not safe to show: %q", address.Address)
		}
	}
}

// A service with several addresses is asked about as a whole, with what each of them was before.
func TestNewAddressesNamesEveryAddress(t *testing.T) {
	scope := vault.Scope{Origin: "https://wiki.example.invalid", Addresses: []vault.ServiceAddress{
		{Purpose: "receive", Address: "imaps://in.example.invalid:993"}, {Purpose: "send", Address: "smtps://out.example.invalid:465"}}}
	moved := approval.FieldChange{Field: approval.AddressField("send"), Purpose: "send",
		Before: "smtps://old.example.invalid:465", After: "smtps://out.example.invalid:465"}
	got := newAddresses(nil, []approval.Change{{Connection: "one", After: scope, Fields: []approval.FieldChange{moved}}})
	if len(got) != 1 || len(got[0].Connections) != 1 || len(got[0].Connections[0].Changes) != 1 {
		t.Fatalf("addresses = %+v, want one with the change", got)
	}
	for _, want := range []string{"https://wiki.example.invalid", "receive imaps://in.example.invalid:993", "send smtps://out.example.invalid:465"} {
		if !strings.Contains(got[0].Address, want) {
			t.Errorf("address %q lacks %q", got[0].Address, want)
		}
	}
	other := scope
	other.Addresses = []vault.ServiceAddress{{Purpose: "receive", Address: "smtps://out.example.invalid:465"},
		{Purpose: "send", Address: "imaps://in.example.invalid:993"}}
	if got := newAddresses(nil, []approval.Change{{Connection: "one", New: true, After: scope},
		{Connection: "two", New: true, After: other}}); len(got) != 2 {
		t.Errorf("addresses = %+v, want two services with swapped addresses apart", got)
	}
}

func TestOpenApprovalsCoverOnlyTheSameState(t *testing.T) {
	state := func(edit func(change *approval.Change)) OpenApprovals {
		change := approval.Change{Connection: "one", New: true, After: vault.Scope{Origin: "https://wiki.example.invalid"}}
		edit(&change)
		open := []approval.Change{change}
		return OpenApprovals{Report: approval.Report{Open: open}, Addresses: newAddresses(nil, open)}
	}
	shown := state(func(*approval.Change) {})
	if !shown.covers(state(func(*approval.Change) {})) {
		t.Error("the same state is not covered")
	}
	for name, edit := range map[string]func(*approval.Change){
		"address":      func(c *approval.Change) { c.After.Origin = "https://moved.example.invalid" },
		"connection":   func(c *approval.Change) { c.Connection = "two" },
		"certificates": func(c *approval.Change) { c.UnconfirmedCertificates = true },
	} {
		if shown.covers(state(edit)) {
			t.Errorf("another %s is covered", name)
		}
	}
	known := shown
	known.Addresses = nil
	if known.covers(shown) {
		t.Error("an address the question did not name is covered")
	}
}
