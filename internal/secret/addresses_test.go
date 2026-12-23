package secret

import (
	"context"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// No secret leaves the vault for a connection whose service gained, lost or changed an address, or changed its
// encryption, until that is approved.
func TestAChangedServiceAddressNeedsApproval(t *testing.T) {
	receive := config.ServiceAddress{Purpose: "receive", URL: "imaps://a.example.test:993"}
	send := config.ServiceAddress{Purpose: "send", URL: "smtps://a.example.test:465"}
	dir := encryptedWiki(t)
	r := attended(dir)
	through := func(addresses ...config.ServiceAddress) error {
		conn := wikiConnection()
		conn.Addresses = addresses
		_, err := r.Resolve(ForConnection(context.Background(), conn), credName, vaultCred(), role)
		return err
	}
	if err := through(); err != nil {
		t.Fatal(err)
	}
	assertApprovalRequired(t, through(receive, send), "wiki")
	approved := wikiConnection()
	approved.Addresses = []config.ServiceAddress{receive, send}
	if err := r.Vault().Approve([]vault.Scope{ScopeOf(approved)}); err != nil {
		t.Fatal(err)
	}
	if err := through(send, receive); err != nil {
		t.Fatalf("Resolve() as approved = %v", err)
	}
	for name, addresses := range map[string][]config.ServiceAddress{
		"removed": {receive}, "all removed": nil,
		"moved":            {receive, {Purpose: "send", URL: "smtps://b.example.test:465"}},
		"other encryption": {receive, {Purpose: "send", URL: "smtp+starttls://a.example.test:465"}},
		"other port":       {receive, {Purpose: "send", URL: "smtps://a.example.test:466"}},
		"swapped":          {{Purpose: "send", URL: receive.URL}, {Purpose: "receive", URL: send.URL}},
		"added":            {receive, send, {Purpose: "third", URL: "https://a.example.test:443"}},
	} {
		t.Run(name, func(t *testing.T) { assertApprovalRequired(t, through(addresses...), "wiki") })
	}
}
