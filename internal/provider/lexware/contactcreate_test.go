package lexware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
)

func TestCreateContactSendsXRechnungOnlyWhenGiven(t *testing.T) {
	const base = `{"roles":{"customer":true},"company":{"name":"Beispiel Amt"}`
	const plain = `{"company":{"name":"Beispiel Amt"},"roles":{"customer":{}},"version":0}`
	for args, want := range map[string]string{
		base + `}`: plain,
		base + `,"x_rechnung":{"buyer_reference":"04011000-12345-34","vendor_number_at_customer":"70123"}}`: strings.TrimSuffix(plain, `}`) +
			`,"xRechnung":{"buyerReference":"04011000-12345-34","vendorNumberAtCustomer":"70123"}}`,
		base + `,"x_rechnung":{"vendor_number_at_customer":"70123"}}`: strings.TrimSuffix(plain, `}`) +
			`,"xRechnung":{"vendorNumberAtCustomer":"70123"}}`,
	} {
		requests := scripted(t, storedGet, contactWriteOK)
		core, _ := writeCore(t)
		_, err := core.Invoke(context.Background(), application.InvokeRequest{
			Operation: "lexware.contacts.create", Connection: "lexware-writer", Confirmed: true,
			Arguments: json.RawMessage(args)})
		if err != nil || len(*requests) != 1 || (*requests)[0].method != http.MethodPost {
			t.Fatalf("requests = %+v, %v", *requests, err)
		}
		if sent, _ := json.Marshal((*requests)[0].body); string(sent) != want {
			t.Errorf("payload = %s\nwant      %s", sent, want)
		}
	}
}

func TestContactXRechnungIsRefusedBeforeIOAndSecretAccess(t *testing.T) {
	refuse(t)
	core, reads := writeCore(t)
	const create = `{"roles":{"customer":true},"company":{"name":"Beispiel Amt"},"x_rechnung":`
	long := strings.Repeat("a", maxName+1)
	for name, call := range map[string]struct{ op, args string }{
		"missing vendor number": {"create", create + `{"buyer_reference":"b"}}`},
		"empty":                 {"create", create + `{"buyer_reference":"","vendor_number_at_customer":"v"}}`},
		"too long":              {"create", create + `{"buyer_reference":"` + long + `","vendor_number_at_customer":"v"}}`},
		"unknown member":        {"create", create + `{"buyer_reference":"b","vendor_number_at_customer":"v","x":1}}`},
		"update": {"update", `{"id":"` + contactID + `","note":"n",` +
			`"x_rechnung":{"buyer_reference":"b","vendor_number_at_customer":"v"}}`},
	} {
		_, err := core.Invoke(context.Background(), application.InvokeRequest{
			Operation: "lexware.contacts." + call.op, Connection: "lexware-writer", Confirmed: true,
			Arguments: json.RawMessage(call.args)})
		if err == nil || application.ErrorCode(err) != "invalid-request" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if reads.Load() != 0 {
		t.Errorf("secret reads = %d", reads.Load())
	}
}
