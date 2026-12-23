package approval

import (
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// Every added, removed and changed address is a change of its own that names its purpose, and none of them is
// approved by a save in passing.
func TestDiffNamesEveryAddress(t *testing.T) {
	approved := vault.Approval{Scope: scopeFixture()}
	approved.Scope.Addresses = []vault.ServiceAddress{{Purpose: "kept", Address: "https://k.example.test:443"},
		{Purpose: "receive", Address: "imaps://a.example.test:993"}, {Purpose: "gone", Address: "smtps://c.example.test:465"}}
	now := scopeFixture()
	now.Addresses = []vault.ServiceAddress{{Purpose: "send", Address: "smtps://b.example.test:465"},
		{Purpose: "receive", Address: "imap+starttls://a.example.test:993"}, {Purpose: "kept", Address: "https://k.example.test:443"}}
	want := []FieldChange{
		{Field: "address gone", Purpose: "gone", Before: "smtps://c.example.test:465", After: "(none)"},
		{Field: "address receive", Purpose: "receive", Before: "imaps://a.example.test:993", After: "imap+starttls://a.example.test:993"},
		{Field: "address send", Purpose: "send", Before: "(none)", After: "smtps://b.example.test:465"},
	}
	fields := diff(approved, now, "", nil)
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("diff() = %+v, want %+v", fields, want)
	}
	change := Change{Before: &approved.Scope, After: now, Fields: fields}
	if DirectApprovable(change) || change.Unnamed() {
		t.Error("a changed address must be named and never approved by a direct save")
	}
	if got := AddressFields(change); !reflect.DeepEqual(got, []string{"address gone", "address kept", "address receive", "address send"}) {
		t.Errorf("AddressFields() = %q", got)
	}
}

// Text that is no address may be a pasted secret: it is masked, and a change it hides is said.
func TestDiffMasksWhatIsNoAddress(t *testing.T) {
	approved := vault.Approval{Scope: scopeFixture()}
	approved.Scope.Addresses = []vault.ServiceAddress{{Purpose: "send", Address: "smtps://user:marker-one" + "@b.example.test"}}
	now := scopeFixture()
	now.Addresses = []vault.ServiceAddress{{Purpose: "send", Address: "marker-two"}}
	fields := diff(approved, now, "", nil)
	if len(fields) != 1 || !fields[0].CredentialsChanged || strings.Contains(fields[0].Before+fields[0].After, "marker") {
		t.Errorf("diff() = %+v, want a masked change that is said", fields)
	}
	if text := AddressesText(now); text != scopeFixture().Origin+", send ***" {
		t.Errorf("AddressesText() = %q", text)
	}
}

// Certificates count for every address of a service, so a yes for one set of addresses is none for another.
func TestCertificatesAreConfirmedForAllAddresses(t *testing.T) {
	scope := func(send string) vault.Scope {
		return vault.Scope{CACertificates: []string{"aa11"}, Addresses: []vault.ServiceAddress{
			{Purpose: "receive", Address: "imaps://a.example.test:993"}, {Purpose: "send", Address: send}}}
	}
	confirmed := confirmedTrust{trustKey(scope("smtps://a.example.test:465")): true}
	for send, want := range map[string]bool{"smtps://a.example.test:465": false, "smtps://b.example.test:465": true} {
		if got := confirmed.unconfirmed(Change{New: true, After: scope(send)}); got != want {
			t.Errorf("new connection at %s: unconfirmed %v, want %v", send, got, want)
		}
		moved := Change{After: scope(send), Fields: []FieldChange{{Field: AddressField("send"), Purpose: "send"}}}
		if got := confirmed.unconfirmed(moved); got != want {
			t.Errorf("connection moved to %s: unconfirmed %v, want %v", send, got, want)
		}
	}
}

// A base URL cannot add an address to the list that is none.
func TestAddressesTextKeepsTheBaseURLOnePiece(t *testing.T) {
	scope := vault.Scope{Origin: "https://a.example.test/, send smtps://b.example.test:465",
		Addresses: []vault.ServiceAddress{{Purpose: "send", Address: "smtps://c.example.test:465"}}}
	if got := AddressesText(scope); strings.Count(got, ", send ") != 1 || !strings.HasSuffix(got, ", send smtps://c.example.test:465") {
		t.Errorf("AddressesText() = %q", got)
	}
}
