package application

import (
	"errors"
	"os"
	"testing"
)

// A request is a note for a person: it has no way to carry certificates or an address, so an agent sets neither,
// and it changes neither the configuration nor an approval.
func TestRequestCannotCarryCertificates(t *testing.T) {
	core, queue, _ := createCore(t)
	before := core.all.Clone()
	for _, field := range []string{"ca_certificates", "certificates", "approve", "addresses", "base_url"} {
		_, err := invokeRequestOf(core, "", `{"kind":"create-connection","provider":"fake","name":"wiki",`+
			`"tools":["fake.pages.list"],"`+field+`":"-----BEGIN CERTIFICATE-----"}`)
		var invalid *InvalidRequestError
		if !errors.As(err, &invalid) {
			t.Errorf("a request with %q = %v, want an invalid request", field, err)
		}
	}
	if _, err := os.Stat(queue.Path()); err == nil {
		t.Error("a refused request was stored")
	}
	if len(core.all.Services) != len(before.Services) || len(core.all.Connections) != len(before.Connections) {
		t.Error("a request changed the configuration")
	}
}
