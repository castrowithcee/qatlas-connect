package lexware

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-connect/internal/application"
	"github.com/castrowithcee/qatlas-connect/internal/provider"
)

// detailVouchers lists every draft and issue tool with its valid arguments and whether it has a total discount.
var detailVouchers = []struct {
	tool     string
	args     func(extra string) json.RawMessage
	discount bool
}{
	{"invoices.create", invoiceDetailArgs, true},
	{"invoices.issue", invoiceDetailArgs, true},
	{"quotations.create", quotationDetailArgs, true},
	{"quotations.issue", quotationDetailArgs, true},
	{"order-confirmations.create", invoiceDetailArgs, true},
	{"order-confirmations.issue", invoiceDetailArgs, true},
	{"credit-notes.create", creditArgs, true},
	{"credit-notes.issue", creditArgs, true},
	{"delivery-notes.create", deliveryArgs, false},
	{"delivery-notes.issue", deliveryArgs, false},
	{"dunnings.create", dunningDetailArgs, false},
}

func invoiceDetailArgs(extra string) json.RawMessage { return draftArgs(articleLine, extra) }

func quotationDetailArgs(extra string) json.RawMessage {
	return draftArgs(articleLine, `,"expiration_date":"2026-10-12T00:00:00+02:00"`+extra)
}

func dunningDetailArgs(extra string) json.RawMessage {
	return draftArgs(articleLine, `,"preceding_voucher_id":"`+precedeID+`"`+extra)
}

func withTaxType(args json.RawMessage, taxType string) json.RawMessage {
	return json.RawMessage(strings.Replace(string(args), `"tax_type":"net"`, `"tax_type":"`+taxType+`"`, 1))
}

// invokeDetail runs a tool through the connection that offers it.
func invokeDetail(core *application.Core, tool string, args json.RawMessage) error {
	connection := "lexware-creator"
	if strings.HasSuffix(tool, ".issue") {
		connection = "lexware-issuer"
	}
	_, err := core.Invoke(context.Background(), application.InvokeRequest{
		Operation: "lexware." + tool, Connection: connection, Arguments: args, Confirmed: true})
	return err
}

// sentBodies records every request body.
func sentBodies(t *testing.T) *[]string {
	t.Helper()
	bodies := &[]string{}
	serve(t, func(request *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
		}
		*bodies = append(*bodies, string(body))
		return jsonResponse(http.StatusCreated, draftReply), nil
	})
	return bodies
}

func TestVoucherDetailsAreSent(t *testing.T) {
	for _, tt := range detailVouchers {
		t.Run(tt.tool, func(t *testing.T) {
			core, bodies := draftCore(t), sentBodies(t)
			taxed := `,"language":"en","tax_sub_type":"distanceSales"`
			total := `"totalPrice":{"currency":"EUR"}`
			if tt.discount {
				taxed += `,"total_discount_absolute":10.5,"total_discount_percentage":2.25`
				total = `"totalPrice":{"currency":"EUR","totalDiscountAbsolute":10.5,"totalDiscountPercentage":2.25}`
			}
			exempt := withTaxType(tt.args(`,"tax_type_note":"Reverse charge"`), "constructionService13b")
			for _, args := range []json.RawMessage{tt.args(taxed), exempt} {
				if err := invokeDetail(core, tt.tool, args); err != nil {
					t.Fatalf("Invoke() = %v", err)
				}
			}
			if len(*bodies) != 2 {
				t.Fatalf("requests = %d, want 2", len(*bodies))
			}
			want := []string{`"language":"en"`, `"taxConditions":{"taxSubType":"distanceSales","taxType":"net"}`}
			if !strings.HasPrefix(tt.tool, "delivery-notes") {
				want = append(want, total)
			}
			for _, part := range want {
				if !strings.Contains((*bodies)[0], part) {
					t.Errorf("body = %s, want %s", (*bodies)[0], part)
				}
			}
			part := `"taxConditions":{"taxType":"constructionService13b","taxTypeNote":"Reverse charge"}`
			if !strings.Contains((*bodies)[1], part) || !strings.Contains((*bodies)[1], `"netAmount":120`) &&
				!strings.HasPrefix(tt.tool, "delivery-notes") {
				t.Errorf("body = %s, want %s", (*bodies)[1], part)
			}
		})
	}
}

func TestEveryTaxTypeIsAccepted(t *testing.T) {
	core, bodies := draftCore(t), sentBodies(t)
	types := []string{"intraCommunitySupply", "constructionService13b", "externalService13b",
		"thirdPartyCountryService", "thirdPartyCountryDelivery"}
	for _, taxType := range types {
		if err := invokeDraft(core, "lexware.invoices.create", withTaxType(invoiceDetailArgs(""), taxType), true); err != nil {
			t.Fatalf("%s: Invoke() = %v", taxType, err)
		}
		if body := (*bodies)[len(*bodies)-1]; !strings.Contains(body, `"taxType":"`+taxType+`"`) {
			t.Errorf("body = %s, want %s", body, taxType)
		}
	}
}

// The expected bytes are those of a request from before the shared members existed.
func TestDraftWithoutVoucherDetailsIsUnchanged(t *testing.T) {
	core, bodies := draftCore(t), sentBodies(t)
	if err := invokeDraft(core, "lexware.invoices.create", draftArgs(`{"type":"text","name":"Note"}`, ""), true); err != nil {
		t.Fatalf("Invoke() = %v", err)
	}
	want := `{"address":{"contactId":"` + invoiceID + `"},"lineItems":[{"name":"Note","type":"text"}],` +
		`"shippingConditions":{"shippingType":"none"},"taxConditions":{"taxType":"net"},` +
		`"totalPrice":{"currency":"EUR"},"voucherDate":"2026-09-12T00:00:00+02:00"}`
	if len(*bodies) != 1 || strings.TrimSpace((*bodies)[0]) != want {
		t.Errorf("bodies = %v, want %s", *bodies, want)
	}
}

func TestInvalidVoucherDetailsEndBeforeIO(t *testing.T) {
	refuse(t)
	core := draftCore(t)
	for _, tt := range detailVouchers {
		invalid := []json.RawMessage{
			tt.args(`,"language":"fr"`),
			tt.args(`,"tax_sub_type":"other"`),
			tt.args(`,"tax_type_note":"x"`),
			withTaxType(tt.args(`,"tax_sub_type":"distanceSales"`), "vatfree"),
			withTaxType(tt.args(""), "photovoltaicEquipment"),
			tt.args(`,"total_discount_percentage":101`),
			tt.args(`,"total_discount_absolute":-1`),
		}
		if !tt.discount {
			invalid = append(invalid, tt.args(`,"total_discount_absolute":1`), tt.args(`,"total_discount_percentage":1`))
		}
		for _, args := range invalid {
			err := invokeDetail(core, tt.tool, args)
			var invalidRequest *provider.InvalidRequestError
			if !errors.As(err, &invalidRequest) {
				t.Errorf("%s %s: error = %v, want invalid-request", tt.tool, args, err)
			}
		}
	}
}
